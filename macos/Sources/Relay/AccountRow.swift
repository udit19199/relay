import RelayCore
import SwiftUI

struct ProviderHeader: View {
    let provider: String
    let count: Int

    var body: some View {
        HStack(spacing: 6) {
            ProviderDot(provider: provider)
            Text(RelayProvider(rawValue: provider)?.displayName ?? provider)
                .font(.system(size: 11, weight: .semibold))
                .foregroundStyle(ProviderDot.color(for: provider))
            if count > 1 {
                Text("\(count)")
                    .font(.system(size: 11).monospacedDigit())
                    .foregroundStyle(.tertiary)
            }
            Spacer()
        }
        .padding(.horizontal, 8)
        .padding(.bottom, 2)
        .accessibilityElement(children: .combine)
    }
}

struct PoolTableRow: View {
    let pool: PooledUsage
    let now: Date
    private let tint = ProviderDot.color(for: RelayProvider.claude.rawValue)

    var body: some View {
        VStack(alignment: .leading, spacing: 5) {
            Text("Combined")
                .font(.system(size: 12, weight: .semibold))
            meter("5h", pool.fiveHour, includesDate: false)
            meter("Week", pool.weekly, includesDate: true)
        }
        .padding(.horizontal, 8)
        .padding(.vertical, 7)
        .background(tint.opacity(0.12), in: RoundedRectangle(cornerRadius: 7, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: 7, style: .continuous).strokeBorder(tint.opacity(0.22), lineWidth: 0.5))
    }

    private func meter(_ label: String, _ window: PooledWindow?, includesDate: Bool) -> UsageMeterRow {
        guard let window else { return UsageMeterRow(label: label, percent: nil, detail: nil, help: "Unavailable", tint: tint) }
        if let next = window.nextResetAt, window.nextResetGainPercent > 0 {
            return UsageMeterRow(
                label: label,
                percent: window.remainingPercent,
                detail: ResetCountdown.short(until: next, now: now),
                help: "Next account refills \(ResetCountdown.timestampText(until: next, includesDate: includesDate))",
                tint: tint
            )
        }
        return UsageMeterRow(label: label, percent: window.remainingPercent, detail: nil, help: "No refill pending", tint: tint)
    }
}

struct AccountRow: View {
    let account: RelayAccount
    let usageState: UsageViewState
    let now: Date
    var onDisable: (() -> Void)? = nil
    var onReset: (() -> Void)? = nil
    var onRemove: (() -> Void)? = nil
    @State private var isHovering = false

    private var title: String {
        guard let email = account.email, let at = email.firstIndex(of: "@") else { return account.providerName }
        return String(email[..<at])
    }

    private var warning: String? {
        if account.disabled { return nil }
        if account.requiresSignIn { return account.statusSummary }
        if account.unavailable {
            guard let usage = usageState.displayedUsage else { return account.statusSummary }
            return usage.isBlocked(at: now) ? account.statusSummary : nil
        }
        return usageState.refreshError
    }

    private var statusOnlyText: String {
        if account.unavailable { return "Rate limited" }
        return "Active · usage not reported"
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 5) {
            HStack(spacing: 6) {
                Text(verbatim: title)
                    .font(.system(size: 12, weight: .medium))
                    .lineLimit(1)
                    .truncationMode(.middle)
                if account.disabled {
                    Text("Disabled")
                        .font(.system(size: 10, weight: .medium))
                        .foregroundStyle(.secondary)
                        .padding(.horizontal, 5)
                        .padding(.vertical, 1)
                        .background(Color.primary.opacity(0.08), in: Capsule())
                }
                if let warning {
                    Image(systemName: "exclamationmark.triangle.fill")
                        .font(.system(size: 10))
                        .foregroundStyle(.orange)
                        .help(warning)
                        .accessibilityLabel(warning)
                }
                Spacer(minLength: 4)
                Menu {
                    actions
                } label: {
                    Image(systemName: "ellipsis")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(.secondary)
                        .frame(width: 22, height: 18)
                        .contentShape(Rectangle())
                }
                .menuStyle(.button)
                .buttonStyle(.plain)
                .menuIndicator(.hidden)
                .fixedSize()
                .opacity(isHovering ? 1 : 0.35)
                .help("Account actions")
                .accessibilityLabel("Actions for \(account.email ?? title)")
            }
            usageContent
                .opacity(account.disabled ? 0.45 : 1)
        }
        .padding(.horizontal, 8)
        .padding(.vertical, 6)
        .background(
            tint.opacity(isHovering ? 0.1 : 0),
            in: RoundedRectangle(cornerRadius: 7, style: .continuous)
        )
        .contentShape(Rectangle())
        .onHover { isHovering = $0 }
        .contextMenu { actions }
        .help("\(account.email ?? account.providerName) · \(account.providerName)")
    }

    @ViewBuilder
    private var actions: some View {
        if let onDisable {
            Button(account.disabled ? "Enable Account" : "Disable Account", action: onDisable)
        }
        if let onReset {
            Button("Reset Cooldown", action: onReset)
        }
        if let onRemove {
            Divider()
            Button("Remove Account…", role: .destructive, action: onRemove)
        }
    }

    @ViewBuilder
    private var usageContent: some View {
        if account.requiresSignIn {
            note(account.statusSummary)
        } else if !account.usesQuotaEndpoint, usageState.displayedUsage == nil {
            note(statusOnlyText)
        } else if let stored = usageState.displayedUsage {
            let usage = stored.current(at: now)
            if let percent = usage.fiveHourRemainingPercent, let resetsAt = usage.fiveHourResetsAt {
                meter("5h", percent, resetsAt, includesDate: false)
            }
            meter("Week", usage.remainingPercent, usage.resetsAt, includesDate: true)
            if let percent = usage.monthlyRemainingPercent, let resetsAt = usage.monthlyResetsAt {
                meter("Month", percent, resetsAt, includesDate: true)
            }
        } else if case let .unavailable(message) = usageState {
            note(message)
        } else {
            UsageMeterRow(label: "Week", percent: nil, detail: nil, help: "Usage is loading", tint: tint)
        }
    }

    private func note(_ text: String) -> some View {
        Text(text)
            .font(.system(size: 11))
            .foregroundStyle(.secondary)
            .lineLimit(2)
    }

    private func meter(_ label: String, _ percent: Int, _ resetsAt: Date, includesDate: Bool) -> UsageMeterRow {
        UsageMeterRow(
            label: label,
            percent: percent,
            detail: ResetCountdown.short(until: resetsAt, now: now),
            help: ResetCountdown.absoluteText(until: resetsAt, includesDate: includesDate),
            tint: tint
        )
    }

    private var tint: Color { ProviderDot.color(for: account.provider) }
}

struct UsageMeterRow: View {
    let label: String
    let percent: Int?
    let detail: String?
    let help: String
    let tint: Color

    var body: some View {
        HStack(spacing: 8) {
            Text(label)
                .font(.system(size: 11))
                .foregroundStyle(.secondary)
                .frame(width: 38, alignment: .leading)
            UsageBar(percent: percent, tint: tint)
            Text(percent.map { "\($0)%" } ?? "—")
                .font(.system(size: 11, weight: .medium).monospacedDigit())
                .foregroundStyle(UsageTint.text(for: percent))
                .frame(width: 36, alignment: .trailing)
            Text(detail ?? "")
                .font(.system(size: 11).monospacedDigit())
                .foregroundStyle(.secondary)
                .lineLimit(1)
                .frame(width: 50, alignment: .trailing)
        }
        .help(help)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("\(label): \(percent.map { "\($0) percent left" } ?? "unavailable"). \(help)")
    }
}

struct UsageBar: View {
    let percent: Int?
    let tint: Color

    var body: some View {
        GeometryReader { proxy in
            ZStack(alignment: .leading) {
                Capsule().fill(tint.opacity(0.16))
                if let percent, percent > 0 {
                    Capsule()
                        .fill(UsageTint.fill(for: percent, tint: tint))
                        .frame(width: max(4, proxy.size.width * CGFloat(min(percent, 100)) / 100))
                }
            }
        }
        .frame(height: 4)
        .frame(maxWidth: .infinity)
    }
}

struct ProviderDot: View {
    let provider: String

    var body: some View {
        Circle()
            .fill(Self.color(for: provider))
            .frame(width: 6, height: 6)
            .accessibilityHidden(true)
    }

    static func color(for provider: String) -> Color {
        switch provider {
        case "claude": Color(red: 0.85, green: 0.47, blue: 0.34)
        case "opencode-go": Color(red: 0.38, green: 0.62, blue: 0.98)
        case "xai": Color.primary
        case "codex": Color(red: 0.36, green: 0.72, blue: 0.82)
        case "devin": Color(red: 0.62, green: 0.48, blue: 0.9)
        default: .secondary
        }
    }
}

enum ResetCountdown {
    static func short(until date: Date, now: Date) -> String {
        guard date > now else { return "full" }
        return duration(date.timeIntervalSince(now))
    }

    static func timestampText(until resetsAt: Date, includesDate: Bool) -> String {
        let date = includesDate
            ? resetsAt.formatted(.dateTime.weekday(.abbreviated).month(.abbreviated).day().hour().minute())
            : resetsAt.formatted(.dateTime.month(.abbreviated).day().hour().minute())
        return date
    }

    static func absoluteText(until resetsAt: Date, includesDate: Bool) -> String {
        "Resets \(timestampText(until: resetsAt, includesDate: includesDate))"
    }

    private static func duration(_ interval: TimeInterval) -> String {
        let totalMinutes = Int(interval / 60)
        if totalMinutes < 1 { return "<1m" }
        if totalMinutes < 60 { return "\(totalMinutes)m" }
        let hours = totalMinutes / 60
        if hours < 24 { return "\(hours)h \(totalMinutes % 60)m" }
        let days = hours / 24
        let remainderHours = hours % 24
        return remainderHours == 0 ? "\(days)d" : "\(days)d \(remainderHours)h"
    }
}

enum UsageTint {
    static func fill(for remainingPercent: Int, tint: Color) -> Color {
        if remainingPercent <= 15 { return Color(nsColor: .systemRed) }
        return tint
    }

    static func text(for remainingPercent: Int?) -> Color {
        guard let remainingPercent else { return .secondary }
        if remainingPercent <= 15 { return Color(nsColor: .systemRed) }
        if remainingPercent <= 35 { return Color(nsColor: .systemOrange) }
        return .primary
    }
}