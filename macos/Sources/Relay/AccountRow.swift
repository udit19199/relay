// SPDX-License-Identifier: MIT
import RelayCore
import SwiftUI

enum UsageTable {
    static let spacing: CGFloat = 10
}

struct PoolTableRow: View {
    let pool: PooledUsage
    let now: Date

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 6) {
                ProviderDot(provider: RelayProvider.claude.rawValue)
                Text("Claude total")
                    .font(.system(size: 13, weight: .semibold))
                Spacer()
            }
            meter("5-hour", pool.fiveHour, includesDate: false)
            meter("Weekly", pool.weekly, includesDate: true)
        }
        .padding(10)
        .background(Color.primary.opacity(0.06), in: RoundedRectangle(cornerRadius: 8, style: .continuous))
    }

    private func meter(_ label: String, _ window: PooledWindow?, includesDate: Bool) -> UsageMeterRow {
        guard let window else { return UsageMeterRow(label: label, percent: nil, detail: "unavailable", help: "Unavailable") }
        if let next = window.nextResetAt, window.nextResetGainPercent > 0 {
            return UsageMeterRow(
                label: label,
                percent: window.remainingPercent,
                detail: ResetCountdown.short(until: next, now: now),
                help: "Next account refills \(ResetCountdown.timestampText(until: next, includesDate: includesDate))"
            )
        }
        return UsageMeterRow(label: label, percent: window.remainingPercent, detail: nil, help: "No refill pending")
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

    // Disabled, rate limited, or a failed refresh: one icon, details on hover.
    private var warning: String? {
        if account.disabled { return account.statusSummary }
        if account.unavailable {
            guard let usage = usageState.displayedUsage else { return account.statusSummary }
            return usage.isBlocked(at: now) ? account.statusSummary : nil
        }
        return usageState.refreshError
    }

    private var statusOnlyText: String {
        if account.disabled { return "disabled · no meter" }
        if account.unavailable { return "limited · no meter" }
        return "active · no meter"
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 7) {
            HStack(spacing: 6) {
                ProviderDot(provider: account.provider)
                Text(verbatim: title)
                    .font(.system(size: 13, weight: .semibold))
                    .lineLimit(1)
                    .truncationMode(.middle)
                if let warning {
                    Image(systemName: "exclamationmark.triangle.fill")
                        .font(.system(size: 9))
                        .foregroundStyle(.orange)
                        .help(warning)
                        .accessibilityLabel(warning)
                }
                Spacer(minLength: 2)
                if onDisable != nil || onReset != nil || onRemove != nil {
                    Menu {
                        if let onDisable {
                            Button(account.disabled ? "Enable Account" : "Disable Account", action: onDisable)
                        }
                        if let onReset {
                            Button("Reset Cooldown", action: onReset)
                        }
                        if onRemove != nil { Divider() }
                        if let onRemove {
                            Button("Remove Account…", role: .destructive, action: onRemove)
                        }
                    } label: {
                        Image(systemName: "ellipsis")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(.secondary)
                            .frame(width: 20, height: 16)
                            .contentShape(Rectangle())
                    }
                    .menuStyle(.button)
                    .buttonStyle(.plain)
                    .menuIndicator(.hidden)
                    .fixedSize()
                    .opacity(isHovering ? 1 : 0.45)
                    .help("Account actions")
                    .accessibilityLabel("Account actions")
                }
            }
            usageContent
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 7)
        .background(
            Color.primary.opacity(isHovering ? 0.04 : 0),
            in: RoundedRectangle(cornerRadius: 8, style: .continuous)
        )
        .contentShape(Rectangle())
        .onHover { isHovering = $0 }
        .help("\(account.email ?? account.providerName) · \(account.providerName)")
    }

    @ViewBuilder
    private var usageContent: some View {
        if !account.usesQuotaEndpoint, usageState.displayedUsage == nil {
            Text(statusOnlyText)
                .font(.system(size: 10.5, weight: .medium))
                .foregroundStyle(.secondary)
                .padding(.leading, 13)
        } else if let stored = usageState.displayedUsage {
            let usage = stored.current(at: now)
            if let percent = usage.fiveHourRemainingPercent, let resetsAt = usage.fiveHourResetsAt {
                meter("5-hour", percent, resetsAt, includesDate: false)
            }
            meter("Weekly", usage.remainingPercent, usage.resetsAt, includesDate: true)
            if let percent = usage.monthlyRemainingPercent, let resetsAt = usage.monthlyResetsAt {
                meter("Monthly", percent, resetsAt, includesDate: true)
            }
        } else {
            let message = if case let .unavailable(message) = usageState { message } else { "Usage is loading" }
            Text(message)
                .font(.system(size: 10.5, weight: .medium))
                .foregroundStyle(.secondary)
                .lineLimit(2)
                .padding(.leading, 13)
        }
    }

    private func meter(_ label: String, _ percent: Int, _ resetsAt: Date, includesDate: Bool) -> UsageMeterRow {
        UsageMeterRow(
            label: label,
            percent: percent,
            detail: ResetCountdown.short(until: resetsAt, now: now),
            help: ResetCountdown.absoluteText(until: resetsAt, includesDate: includesDate)
        )
    }
}

struct UsageMeterRow: View {
    let label: String
    let percent: Int?
    let detail: String?
    let help: String

    var body: some View {
        HStack(spacing: 8) {
            Text(label)
                .font(.system(size: 10.5, weight: .medium))
                .foregroundStyle(.secondary)
                .frame(width: 48, alignment: .leading)
            if percent == nil {
                Capsule()
                    .fill(Color.primary.opacity(0.12))
                    .frame(height: 5)
                    .frame(maxWidth: .infinity)
            } else {
                ProgressView(value: Double(percent ?? 0), total: 100)
                    .progressViewStyle(.linear)
                    .tint(UsageTint.color(for: percent))
                    .frame(maxWidth: .infinity)
            }
            Text(percent.map { "\($0)% left" } ?? "—")
                .font(.system(size: 10.5, weight: .semibold).monospacedDigit())
                .foregroundStyle(UsageTint.color(for: percent))
                .lineLimit(1)
                .frame(width: 62, alignment: .leading)
            Text(detail ?? "")
                .font(.system(size: 10.5, weight: .medium).monospacedDigit())
                .foregroundStyle(.secondary)
                .lineLimit(1)
                .frame(width: 56, alignment: .trailing)
        }
        .padding(.leading, 13)
        .help(help)
    }
}

struct ProviderDot: View {
    let provider: String

    var body: some View {
        Circle()
            .fill(Self.color(for: provider))
            .frame(width: 7, height: 7)
            .accessibilityHidden(true)
    }

    static func color(for provider: String) -> Color {
        switch provider {
        case "claude": Color(red: 0.85, green: 0.47, blue: 0.34)
        case "opencode-go": Color(red: 0.38, green: 0.62, blue: 0.98)
        case "xai": Color.primary
        case "codex": Color(red: 0.45, green: 0.75, blue: 0.45)
        case "devin": Color(red: 0.62, green: 0.48, blue: 0.9)
        default: .secondary
        }
    }
}

/// Codex-bar style reset countdowns: how long until this window comes back.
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
        if totalMinutes < 1 { return "a moment" }
        if totalMinutes < 60 { return "\(totalMinutes)m" }
        let hours = totalMinutes / 60
        if hours < 24 { return "\(hours)h \(totalMinutes % 60)m" }
        let days = hours / 24
        let remainderHours = hours % 24
        return remainderHours == 0 ? "\(days)d" : "\(days)d \(remainderHours)h"
    }
}

enum UsageTint {
    static func color(for remainingPercent: Int?) -> Color {
        guard let remainingPercent else { return .secondary }
        if remainingPercent <= 30 { return Color(red: 0.91, green: 0.43, blue: 0.42) }
        if remainingPercent <= 70 { return Color(red: 0.91, green: 0.72, blue: 0.34) }
        return Color(red: 0.43, green: 0.81, blue: 0.55)
    }
}
