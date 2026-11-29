// SPDX-License-Identifier: MIT
import RelayCore
import SwiftUI

@main
struct RelayApp: App {
    @StateObject private var model: AppModel

    init() {
        _model = StateObject(wrappedValue: AppModel.live())
    }

    var body: some Scene {
        MenuBarExtra {
            MenuPanelView(model: model)
                .frame(width: 430, height: 540)
                .task { await model.startBackgroundUsageRefresh() }
        } label: {
            Text(menuTitle)
        }
        .menuBarExtraStyle(.window)
    }

    private var menuTitle: String {
        let pool = model.pooledUsage(at: Date())
        let percents = [pool.fiveHour?.remainingPercent, pool.weekly?.remainingPercent].compactMap { $0 }
        if let percent = percents.min() { return "\(percent)%" }
        return "Relay"
    }
}
