import Foundation

/// Finds the local Google Drive for desktop folder (no Drive API involved).
public enum DriveLocator {
    /// `~/Library/CloudStorage/GoogleDrive-<account>/My Drive`, preferring the plain account
    /// folder over leftovers like "GoogleDrive-x (16-08-24 10:09 AM)" from old installs.
    public static func defaultRoot(home: URL = FileManager.default.homeDirectoryForCurrentUser) -> URL? {
        let cloud = home.appendingPathComponent("Library/CloudStorage")
        let names = (try? FileManager.default.contentsOfDirectory(atPath: cloud.path)) ?? []
        return names
            .filter { $0.hasPrefix("GoogleDrive-") }
            .sorted { ($0.contains(" ") ? 1 : 0, $0.count, $0) < ($1.contains(" ") ? 1 : 0, $1.count, $1) }
            .lazy
            .map { cloud.appendingPathComponent($0).appendingPathComponent("My Drive") }
            .first { FileManager.default.fileExists(atPath: $0.path) }
    }
}
