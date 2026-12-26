import ExcalidriveCore
import Foundation

/// Persistent app settings (UserDefaults) and app-support locations.
/// EXCALIDRIVE_ROOT / EXCALIDRIVE_SUPPORT_DIR isolate test runs from real settings.
struct Settings {
    private static let env = ProcessInfo.processInfo.environment
    private let defaults = env["EXCALIDRIVE_ROOT"] == nil
        ? UserDefaults.standard
        : UserDefaults(suiteName: "excalidrive-test")!

    static let supportDir: URL = {
        let base = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
        let dir = env["EXCALIDRIVE_SUPPORT_DIR"].map { URL(fileURLWithPath: $0) }
            ?? base.appendingPathComponent("Excalidrive")
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        return dir
    }()

    static var backupDir: URL { supportDir.appendingPathComponent("backups") }
    static var libraryFile: URL { supportDir.appendingPathComponent("library.excalidrawlib") }

    /// Startup folder: EXCALIDRIVE_ROOT (tests) > ROOT in ~/.config/excalidrive/config
    /// > last folder chosen in the app > Google Drive's "My Drive".
    var root: URL? {
        get {
            if let env = Self.env["EXCALIDRIVE_ROOT"] { return URL(fileURLWithPath: env) }
            if let configured = Config.load().root { return configured }
            if let saved = defaults.string(forKey: "root"), FileManager.default.fileExists(atPath: saved) {
                return URL(fileURLWithPath: saved)
            }
            return DriveLocator.defaultRoot()
        }
        nonmutating set { defaults.set(newValue?.path, forKey: "root") }
    }

    var pngOnSave: Bool {
        get { defaults.bool(forKey: "pngOnSave") }
        nonmutating set { defaults.set(newValue, forKey: "pngOnSave") }
    }

    /// Absolute paths of recently opened diagrams, newest first.
    var recent: [String] {
        get { defaults.stringArray(forKey: "recent") ?? [] }
        nonmutating set { defaults.set(Array(newValue.prefix(20)), forKey: "recent") }
    }

    func noteRecent(_ url: URL) {
        recent = [url.path] + recent.filter { $0 != url.path }
    }
}
