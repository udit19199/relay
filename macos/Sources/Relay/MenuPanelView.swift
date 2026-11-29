// SPDX-License-Identifier: MIT
import RelayCore
import AppKit
import SwiftUI

struct MenuPanelView: View {
    @ObservedObject var model: AppModel
    @State private var flow: AddFlow?
    @State private var signIn: SignInStart?
    @State private var apiKey = ""
    @State private var keyError: String?
    @State private var isSavingKey = false
    @State private var removingAccount: RelayAccount?
    @State private var copiedCode = false

    var body: some View {
        VStack(spacing: 0) {
            if let error = model.visibleError {
                ErrorBanner(error: error, dismiss: model.dismissError)
                Divider()
            }
            if let flow {
                addView(flow)
            } else {
                accountList
                Divider()
                footer
            }
        }
        .background(Color(nsColor: .windowBackgroundColor))
        .onChange(of: model.isAddingAccount) { _, isAdding in
            if !isAdding, flow == .oauthWaiting {
                flow = nil
                signIn = nil
            }
        }
        .confirmationDialog(
            removingAccount.map { "Remove \($0.email ?? $0.providerName)?" } ?? "Remove account",
            isPresented: Binding(get: { removingAccount != nil }, set: { if !$0 { removingAccount = nil } }),
            titleVisibility: .visible
        ) {
            if let account = removingAccount {
                Button("Remove", role: .destructive) {
                    removingAccount = nil
                    Task { await model.removeAccount(id: account.id) }
                }
            }
            Button("Cancel", role: .cancel) { removingAccount = nil }
        } message: {
            Text("This deletes the credential from Relay. Requests stop using this account.")
        }
    }

    private var accountList: some View {
        ScrollView {
            TimelineView(.periodic(from: .now, by: 30)) { context in
                VStack(alignment: .leading, spacing: 8) {
                    if model.accounts.isEmpty {
                        Text("No accounts yet")
                            .font(.headline)
                            .frame(maxWidth: .infinity)
                            .padding(.top, 34)
                        Text("Add an account to see its limits here.")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                            .frame(maxWidth: .infinity)
                    } else {
                        if claudeAccounts.count > 1 {
                            PoolTableRow(pool: model.pooledUsage(at: context.date), now: context.date)
                        }
                        ForEach(model.accounts) { account in
                            AccountLine(
                                account: account,
                                usageState: model.usageStates[account.id] ?? .idle,
                                now: context.date,
                                disable: { Task { await model.setAccountDisabled(id: account.id, disabled: !account.disabled) } },
                                reset: { Task { await model.resetCooldown(id: account.id) } },
                                remove: { removingAccount = account }
                            )
                        }
                    }
                }
                .padding(10)
            }
        }
    }

    private var claudeAccounts: [RelayAccount] {
        model.accounts.filter { $0.provider == RelayProvider.claude.rawValue }
    }

    private var footer: some View {
        HStack {
            Button { flow = .chooseProvider } label: {
                Label("Add Account", systemImage: "plus")
            }
            .disabled(model.isMutating || model.isAddingAccount)
            Spacer()
            Button {
                NSApp.terminate(nil)
            } label: {
                Image(systemName: "power")
            }
            .keyboardShortcut("q", modifiers: .command)
            .help("Quit Relay")
        }
        .padding(10)
    }

    @ViewBuilder
    private func addView(_ flow: AddFlow) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            switch flow {
            case .chooseProvider:
                Text("Add an account").font(.headline)
                Text("Relay uses every enabled account at once.")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                ForEach(RelayProvider.allCases, id: \.self) { provider in
                    Button {
                        if provider.usesAPIKey {
                            self.flow = .openCodeKey
                        } else {
                            startOAuth(provider)
                        }
                    } label: {
                        HStack {
                            ProviderDot(provider: provider.rawValue)
                            Text(provider.displayName)
                            Spacer()
                            Text(provider.usesAPIKey ? "API key" : "Sign in")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                        }
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .padding(.vertical, 4)
                }
                HStack {
                    Spacer()
                    Button("Cancel") { self.flow = nil }
                }

            case .oauthWaiting:
                Text("Finish signing in").font(.headline)
                if let signIn, signIn.flow == "device", let code = signIn.userCode {
                    Text("Enter this code for xAI:")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    HStack {
                        Text(code).font(.title3.monospaced().weight(.semibold))
                        Button(copiedCode ? "Copied" : "Copy") {
                            NSPasteboard.general.clearContents()
                            NSPasteboard.general.setString(code, forType: .string)
                            copiedCode = true
                            Task {
                                try? await Task.sleep(for: .seconds(1.5))
                                copiedCode = false
                            }
                        }
                    }
                }
                HStack {
                    ProgressView().controlSize(.small)
                    Text(signIn?.flow == "device" ? "Complete the device sign-in in your browser." : "Complete sign-in in your browser.")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
                if let url = signIn?.url {
                    Button("Open Sign-In Page Again") { NSWorkspace.shared.open(url) }
                }
                HStack {
                    Spacer()
                    Button("Cancel Sign-In") {
                        model.cancelAddingAccount()
                        self.signIn = nil
                        self.flow = nil
                    }
                }

            case .openCodeKey:
                Text("Add OpenCode Go").font(.headline)
                Text("Relay checks the key before saving it.")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                SecureField("API key", text: $apiKey)
                    .textFieldStyle(.roundedBorder)
                    .onSubmit(saveKey)
                if let keyError {
                    Text(keyError).font(.caption).foregroundStyle(.red)
                }
                HStack {
                    Spacer()
                    Button("Cancel") { self.flow = nil }
                    Button(action: saveKey) {
                        if isSavingKey { ProgressView().controlSize(.mini) }
                        Text(isSavingKey ? "Checking…" : "Add Account")
                    }
                    .disabled(isSavingKey || apiKey.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                }
            }
        }
        .padding(14)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
    }

    private func startOAuth(_ provider: RelayProvider) {
        Task {
            guard let start = await model.beginSignIn(provider: provider) else { return }
            signIn = start
            if let url = start.url { NSWorkspace.shared.open(url) }
            flow = .oauthWaiting
        }
    }

    private func saveKey() {
        guard !isSavingKey else { return }
        isSavingKey = true
        keyError = nil
        Task {
            let error = await model.addOpenCodeGoAccount(apiKey: apiKey)
            isSavingKey = false
            if let error {
                keyError = error
            } else {
                apiKey = ""
                flow = nil
            }
        }
    }
}

private enum AddFlow: Equatable {
    case chooseProvider
    case oauthWaiting
    case openCodeKey
}

private struct AccountLine: View {
    let account: RelayAccount
    let usageState: UsageViewState
    let now: Date
    let disable: () -> Void
    let reset: () -> Void
    let remove: () -> Void

    var body: some View {
        HStack(alignment: .center, spacing: 10) {
            ProviderDot(provider: account.provider)
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 5) {
                    Text(title).font(.callout.weight(.medium)).lineLimit(1)
                    if account.disabled || account.unavailable {
                        Image(systemName: "exclamationmark.triangle.fill")
                            .font(.system(size: 9))
                            .foregroundStyle(.orange)
                            .help(account.statusSummary)
                    }
                }
                Text(subtitle).font(.caption).foregroundStyle(.secondary).lineLimit(1)
            }
            Spacer()
            usageText
            Menu {
                Button(account.disabled ? "Enable Account" : "Disable Account", action: disable)
                Button("Reset Cooldown", action: reset)
                Divider()
                Button("Remove Account…", role: .destructive, action: remove)
            } label: {
                Image(systemName: "ellipsis")
                    .frame(width: 28, height: 24)
                    .contentShape(Rectangle())
            }
            .menuIndicator(.hidden)
            .accessibilityLabel("Account actions")
        }
        .padding(.horizontal, 8)
        .padding(.vertical, 7)
        .background(Color.primary.opacity(0.035), in: RoundedRectangle(cornerRadius: 8))
    }

    private var title: String {
        if let email = account.email, let at = email.firstIndex(of: "@") { return String(email[..<at]) }
        return account.displayName
    }

    private var subtitle: String {
        if account.disabled { return "\(account.providerName) · disabled" }
        if account.unavailable { return "\(account.providerName) · \(account.statusSummary)" }
        return account.providerName
    }

    @ViewBuilder
    private var usageText: some View {
        if let usage = usageState.displayedUsage?.current(at: now) {
            HStack(spacing: 8) {
                if let five = usage.fiveHourRemainingPercent {
                    Text("5h \(five)%").foregroundStyle(UsageTint.color(for: five))
                }
                Text("wk \(usage.remainingPercent)%").foregroundStyle(UsageTint.color(for: usage.remainingPercent))
                if let monthly = usage.monthlyRemainingPercent {
                    Text("mo \(monthly)%").foregroundStyle(UsageTint.color(for: monthly))
                }
            }
            .font(.caption.monospacedDigit().weight(.medium))
        } else {
            Text(account.provider == "xai" ? "status only" : "—")
                .font(.caption)
                .foregroundStyle(.secondary)
        }
    }
}

private struct ErrorBanner: View {
    let error: OperationError
    let dismiss: () -> Void

    var body: some View {
        HStack(alignment: .top) {
            Image(systemName: "exclamationmark.triangle.fill").foregroundStyle(.orange)
            VStack(alignment: .leading, spacing: 2) {
                Text(error.title).font(.caption.weight(.semibold))
                Text(error.message).font(.caption).foregroundStyle(.secondary)
            }
            Spacer()
            Button("Dismiss", action: dismiss).font(.caption)
        }
        .padding(10)
    }
}
