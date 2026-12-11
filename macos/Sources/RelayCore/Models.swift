import Foundation

public struct WeeklyUsage: Codable, Equatable, Sendable {
    public let remainingPercent: Int
    public let resetsAt: Date
    public let fiveHourRemainingPercent: Int?
    public let fiveHourResetsAt: Date?
    public let monthlyRemainingPercent: Int?
    public let monthlyResetsAt: Date?

    public init(
        remainingPercent: Int,
        resetsAt: Date,
        fiveHourRemainingPercent: Int? = nil,
        fiveHourResetsAt: Date? = nil,
        monthlyRemainingPercent: Int? = nil,
        monthlyResetsAt: Date? = nil
    ) {
        self.remainingPercent = remainingPercent
        self.resetsAt = resetsAt
        self.fiveHourRemainingPercent = fiveHourRemainingPercent
        self.fiveHourResetsAt = fiveHourResetsAt
        self.monthlyRemainingPercent = monthlyRemainingPercent
        self.monthlyResetsAt = monthlyResetsAt
    }
}

public enum UsageViewState: Equatable, Sendable {
    case idle
    case loaded(WeeklyUsage)
    case stale(WeeklyUsage, String)
    case unavailable(String)

    public var displayedUsage: WeeklyUsage? {
        switch self {
        case let .loaded(usage), let .stale(usage, _):
            usage
        case .idle, .unavailable:
            nil
        }
    }

    public var refreshError: String? {
        guard case let .stale(_, message) = self else { return nil }
        return message
    }
}

public struct OperationError: LocalizedError, Equatable, Sendable {
    public let title: String
    public let message: String
    public let underlyingDescription: String?

    public init(title: String, message: String, underlyingDescription: String?) {
        self.title = title
        self.message = message
        self.underlyingDescription = underlyingDescription
    }

    public var errorDescription: String? {
        "\(title): \(message)"
    }
}

extension WeeklyUsage {
    public func current(at now: Date) -> WeeklyUsage {
        let fiveHourReset = fiveHourResetsAt.map { $0 <= now } ?? false
        let monthlyReset = monthlyResetsAt.map { $0 <= now } ?? false
        return WeeklyUsage(
            remainingPercent: resetsAt <= now ? 100 : remainingPercent,
            resetsAt: resetsAt,
            fiveHourRemainingPercent: fiveHourReset ? 100 : fiveHourRemainingPercent,
            fiveHourResetsAt: fiveHourResetsAt,
            monthlyRemainingPercent: monthlyReset ? 100 : monthlyRemainingPercent,
            monthlyResetsAt: monthlyResetsAt
        )
    }

    public func isBlocked(at now: Date) -> Bool {
        let usage = current(at: now)
        return usage.remainingPercent == 0 || usage.fiveHourRemainingPercent == 0
            || usage.monthlyRemainingPercent == 0
    }
}

public struct PooledWindow: Equatable, Sendable {
    public let remainingPercent: Int
    public let nextResetAt: Date?
    public let nextResetGainPercent: Int
}

public struct PooledAccountUsage: Equatable, Sendable {
    public let usage: WeeklyUsage
    public let capacity: Int

    public init(usage: WeeklyUsage, capacity: Int = 1) {
        self.usage = usage
        self.capacity = capacity
    }
}

public struct PooledUsage: Equatable, Sendable {
    public let fiveHour: PooledWindow?
    public let weekly: PooledWindow?

    public init(usages: [PooledAccountUsage], now: Date) {
        let current = usages.map { (usage: $0.usage.current(at: now), capacity: max(1, $0.capacity)) }
        weekly = Self.pool(current.map { ($0.usage.remainingPercent, $0.usage.resetsAt, $0.capacity) }, now: now)
        fiveHour = Self.pool(current.compactMap { entry in
            guard let percent = entry.usage.fiveHourRemainingPercent,
                  let resetsAt = entry.usage.fiveHourResetsAt else { return nil }
            if entry.usage.remainingPercent == 0 { return (0, max(resetsAt, entry.usage.resetsAt), entry.capacity) }
            return (percent, resetsAt, entry.capacity)
        }, now: now)
    }

    private static func pool(_ windows: [(percent: Int, resetsAt: Date, capacity: Int)], now: Date) -> PooledWindow? {
        guard !windows.isEmpty else { return nil }
        let capacity = Double(windows.map(\.capacity).reduce(0, +))
        guard capacity > 0 else { return nil }
        let total = windows.map { Double($0.percent) * Double($0.capacity) }.reduce(0, +) / capacity
        let refilling = windows.filter { $0.percent < 100 && $0.resetsAt > now }
        let next = refilling.map(\.resetsAt).min()
        let gain = next.map { soonest in
            refilling.filter { $0.resetsAt.timeIntervalSince(soonest) < 60 }
                .map { Double(100 - $0.percent) * Double($0.capacity) / capacity }
                .reduce(0, +)
        } ?? 0
        return PooledWindow(
            remainingPercent: Int(total.rounded()),
            nextResetAt: next,
            nextResetGainPercent: Int(gain.rounded())
        )
    }
}
