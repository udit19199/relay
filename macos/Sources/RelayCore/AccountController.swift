import Foundation

@MainActor
open class AccountController {
    public var onChange: (@MainActor () -> Void)?
    public private(set) var accounts: [RelayAccount] = [] { didSet { onChange?() } }
    public private(set) var usageStates: [String: UsageViewState] = [:] { didSet { onChange?() } }
    public private(set) var isMutating = false { didSet { onChange?() } }
    public private(set) var isAddingAccount = false { didSet { onChange?() } }
    public private(set) var addingState: String? { didSet { onChange?() } }
    public var visibleError: OperationError? { didSet { onChange?() } }

    private let client: RelayClient
    private var hasStarted = false
    private var usageRefreshTask: Task<Void, Never>?
    private var nextUsageRefreshTask: Task<Void, Never>?
    private var addAccountTask: Task<Void, Never>?
    private var backgroundUsageRefreshInterval: Duration = .seconds(30)
    private var isBackgroundUsageRefreshEnabled = false
    private var lastQuotaSuccess: [String: Date] = [:]
    private var lastQuotaAttempt: [String: Date] = [:]
    private let quotaFetchInterval: TimeInterval = 5 * 60
    private let quotaFailureGrace: TimeInterval = 15 * 60

    public init(client: RelayClient) {
        self.client = client
    }

    public func pooledUsage(at now: Date) -> PooledUsage {
        PooledUsage(
            usages: accounts.filter { !$0.disabled && $0.provider == RelayProvider.claude.rawValue }
                .compactMap { account in
                    usageStates[account.id]?.displayedUsage.map {
                        PooledAccountUsage(usage: $0, capacity: account.capacity)
                    }
                },
            now: now
        )
    }

    public func start() async {
        guard !hasStarted else { return }
        hasStarted = true
        await refreshAccounts()
    }

    public func refreshAccounts() async {
        isMutating = true
        defer { isMutating = false }
        do {
            accounts = try await client.listAccounts()
            usageStates = usageStates.filter { id, _ in accounts.contains(where: { $0.id == id }) }
        } catch {
            showError(error)
        }
    }

    public func refreshWeeklyUsage() {
        if isBackgroundUsageRefreshEnabled {
            scheduleNextWeeklyUsageRefresh()
        }
        guard !isMutating, !accounts.isEmpty, usageRefreshTask == nil else { return }
        usageRefreshTask = Task { [weak self] in
            guard let self else { return }
            await self.performWeeklyUsageRefresh()
            self.usageRefreshTask = nil
        }
    }

    public func waitForWeeklyUsageRefresh() async {
        await usageRefreshTask?.value
    }

    public func startBackgroundUsageRefresh(every interval: Duration = .seconds(30)) async {
        backgroundUsageRefreshInterval = interval
        isBackgroundUsageRefreshEnabled = true
        await start()
        refreshWeeklyUsage()
    }

    public func stopBackgroundUsageRefresh() {
        isBackgroundUsageRefreshEnabled = false
        nextUsageRefreshTask?.cancel()
        nextUsageRefreshTask = nil
    }

    private func scheduleNextWeeklyUsageRefresh() {
        nextUsageRefreshTask?.cancel()
        let interval = backgroundUsageRefreshInterval
        nextUsageRefreshTask = Task { [weak self] in
            do {
                try await Task.sleep(for: interval)
            } catch {
                return
            }
            guard !Task.isCancelled, let self else { return }
            self.nextUsageRefreshTask = nil
            self.refreshWeeklyUsage()
        }
    }

    private func performWeeklyUsageRefresh() async {
        guard !Task.isCancelled else { return }
        do {
            let listed = try await client.listAccounts()
            guard !Task.isCancelled else { return }
            let knownIDs = Set(listed.map(\.id))
            accounts = listed
            for account in listed {
                if account.usesQuotaEndpoint {
                    await refreshQuota(for: account)
                } else if let usage = account.relayUsage() {
                    usageStates[account.id] = .loaded(usage)
                } else {
                    usageStates[account.id] = .unavailable("Relay returned no weekly usage window for this account.")
                }
            }
            usageStates = usageStates.filter { knownIDs.contains($0.key) }
        } catch {
            guard !Task.isCancelled else { return }
            for account in accounts {
                if let cached = usageStates[account.id]?.displayedUsage {
                    usageStates[account.id] = .stale(cached, error.localizedDescription)
                } else {
                    usageStates[account.id] = .unavailable(error.localizedDescription)
                }
            }
            if accounts.isEmpty {
                showError(error)
            }
        }
    }

    private func refreshQuota(for account: RelayAccount) async {
        let now = Date()
        let cached = usageStates[account.id]?.displayedUsage
        if let last = lastQuotaAttempt[account.id],
           now.timeIntervalSince(last) < quotaFetchInterval
        {
            return
        }
        lastQuotaAttempt[account.id] = now
        do {
            usageStates[account.id] = .loaded(try await client.fetchQuota(authIndex: account.authIndex))
            lastQuotaSuccess[account.id] = now
        } catch {
            guard let cached else {
                if let usage = account.relayUsage() {
                    usageStates[account.id] = .loaded(usage)
                } else {
                    usageStates[account.id] = .unavailable(error.localizedDescription)
                }
                return
            }
            let lastSuccess = lastQuotaSuccess[account.id] ?? .distantPast
            if now.timeIntervalSince(lastSuccess) > quotaFailureGrace {
                usageStates[account.id] = .stale(cached, error.localizedDescription)
            }
        }
    }

    public func beginSignIn(provider: RelayProvider) async -> SignInStart? {
        guard !isMutating, !isAddingAccount else { return nil }
        visibleError = nil
        isAddingAccount = true
        do {
            let start = try await client.startSignIn(provider: provider)
            addingState = start.state
            addAccountTask = Task { [weak self] in
                guard let self else { return }
                await self.pollAddAccount(state: start.state)
                self.isAddingAccount = false
                self.addingState = nil
                self.addAccountTask = nil
            }
            return start
        } catch {
            isAddingAccount = false
            showError(error)
            return nil
        }
    }

    public func beginClaudeSignIn() async -> URL? {
        await beginSignIn(provider: .claude)?.url
    }

    public func addOpenCodeGoAccount(apiKey: String) async -> String? {
        let key = apiKey.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !key.isEmpty else { return "Paste an OpenCode Go API key." }
        guard !isMutating else { return "Relay is busy. Try again." }
        isMutating = true
        defer { isMutating = false }
        let name = "opencode-go-\(UUID().uuidString.prefix(8).lowercased()).json"
        do {
            let json = try JSONSerialization.data(withJSONObject: [
                "type": RelayProvider.openCodeGo.rawValue, "label": "OpenCode Go", "api_key": key,
            ])
            try await client.uploadAuthFile(name: name, json: json)
            var added: RelayAccount?
            for _ in 0 ..< 10 {
                accounts = try await client.listAccounts()
                if let match = accounts.first(where: { $0.name == name }) { added = match; break }
                try await Task.sleep(for: .milliseconds(300))
            }
            guard let added else { return "Relay saved the key but did not load it. Check Relay's log." }
            do {
                usageStates[added.id] = .loaded(try await client.fetchQuota(authIndex: added.authIndex))
                lastQuotaSuccess[added.id] = Date()
                return nil
            } catch RelayError.keyRejected {
                try? await client.removeAccount(name: name)
                accounts = (try? await client.listAccounts()) ?? accounts
                return "OpenCode Go did not accept this key."
            } catch {
                usageStates[added.id] = .unavailable(error.localizedDescription)
                return nil
            }
        } catch {
            return error.localizedDescription
        }
    }

    public func cancelAddingAccount() {
        let state = addingState
        addAccountTask?.cancel()
        addAccountTask = nil
        isAddingAccount = false
        addingState = nil
        if let state {
            Task { [client] in await client.cancelAddAccount(state: state) }
        }
    }

    private func pollAddAccount(state: String) async {
        let deadline = Date().addingTimeInterval(5 * 60)
        while Date() < deadline {
            if Task.isCancelled { return }
            do {
                if try await client.pollAddAccount(state: state) == .done {
                    await refreshAccounts()
                    refreshWeeklyUsage()
                    return
                }
            } catch {
                showError(error)
                return
            }
            try? await Task.sleep(for: .seconds(2))
        }
        showError(RelayError.serverMessage("Sign-in timed out after 5 minutes. Try again."))
    }

    public func setAccountDisabled(id: String, disabled: Bool) async {
        guard let account = accounts.first(where: { $0.id == id }), !isMutating else { return }
        isMutating = true
        defer { isMutating = false }
        do {
            try await client.setAccountDisabled(name: account.name, disabled: disabled)
            await refreshAccounts()
        } catch {
            showError(error)
        }
    }

    public func resetCooldown(id: String) async {
        guard let account = accounts.first(where: { $0.id == id }), !isMutating else { return }
        isMutating = true
        defer { isMutating = false }
        do {
            try await client.resetCooldown(authIndex: account.authIndex)
            await refreshAccounts()
            refreshWeeklyUsage()
        } catch {
            showError(error)
        }
    }

    public func removeAccount(id: String) async {
        guard let account = accounts.first(where: { $0.id == id }), !isMutating else { return }
        isMutating = true
        await cancelUsageRefresh()
        defer { isMutating = false; refreshWeeklyUsage() }
        do {
            try await client.removeAccount(name: account.name)
            await refreshAccounts()
            usageStates[id] = nil
        } catch {
            showError(error)
        }
    }

    public func dismissError() {
        visibleError = nil
    }

    private func cancelUsageRefresh() async {
        usageRefreshTask?.cancel()
        await usageRefreshTask?.value
    }

    private func showError(_ error: any Error) {
        visibleError = OperationError(
            title: "Operation failed",
            message: error.localizedDescription,
            underlyingDescription: String(describing: error)
        )
    }
}
