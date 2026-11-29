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
        .frame(width: 430, height: panelHeight)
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
                        if model.accounts.contains(where: { $0.usesQuotaEndpoint }) {
                            UsageTableHeader()
                        }
                        if claudeAccounts.count > 1 {
                            PoolTableRow(pool: model.pooledUsage(at: context.date), now: context.date)
                        }
                        ForEach(model.accounts) { account in
                            AccountRow(
                                account: account,
                                usageState: model.usageStates[account.id] ?? .idle,
                                now: context.date,
                                onDisable: { Task { await model.setAccountDisabled(id: account.id, disabled: !account.disabled) } },
                                onReset: { Task { await model.resetCooldown(id: account.id) } },
                                onRemove: { removingAccount = account }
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

    private var panelHeight: CGFloat {
        if let flow {
            switch flow {
            case .chooseProvider: return 320
            case .oauthWaiting: return signIn?.flow == "device" ? 270 : 230
            case .openCodeKey: return 230
            }
        }
        if model.accounts.isEmpty { return 180 }
        let rowCount = model.accounts.count + (claudeAccounts.count > 1 ? 1 : 0)
        let rowHeights = CGFloat(rowCount) * 40 + CGFloat(max(rowCount - 1, 0)) * 8
        let headerHeight: CGFloat = model.accounts.contains(where: { $0.usesQuotaEndpoint }) ? 20 : 0
        let errorHeight: CGFloat = model.visibleError == nil ? 0 : 46
        return min(540, max(190, 20 + headerHeight + rowHeights + 43 + 20 + errorHeight))
    }

    private var footer: some View {
        HStack {
            Button { flow = .chooseProvider } label: {
                Label("Add Account", systemImage: "plus")
            }
            .controlSize(.small)
            .disabled(model.isMutating || model.isAddingAccount)
            Spacer()
            Button {
                NSApp.terminate(nil)
            } label: {
                Image(systemName: "power")
            }
            .buttonStyle(.borderless)
            .controlSize(.small)
            .keyboardShortcut("q", modifiers: .command)
            .help("Quit Relay")
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 8)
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
                            Task { @MainActor in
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
