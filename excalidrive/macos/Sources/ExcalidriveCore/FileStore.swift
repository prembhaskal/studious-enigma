import CryptoKit
import Foundation

public enum FileStoreError: Error, LocalizedError, Equatable {
    case badPath(String)
    case notAScene
    case notADiagram(String)
    case notAPNG
    case missingFolder(String)
    case verifyFailed(String)

    public var errorDescription: String? {
        switch self {
        case .badPath(let p): return "Invalid path: \(p)"
        case .notAScene: return "Refusing to write: content is not an Excalidraw scene"
        case .notADiagram(let p): return "Not an .excalidraw file: \(p)"
        case .notAPNG: return "Refusing to write: content is not a PNG"
        case .missingFolder(let p): return "Folder does not exist: \(p)"
        case .verifyFailed(let p):
            return "Wrote \(p) but read back different bytes; the previous version is in the backups folder"
        }
    }
}

public struct Entry: Equatable {
    public let name: String
    public let path: String // relative to root
    public let isDirectory: Bool
    public let modified: Date
}

public enum SaveOutcome: Equatable {
    /// Written (or already identical). `backup` is the copy of the replaced version, if any.
    case saved(fingerprint: String, backup: URL?)
    /// The file on disk is not the version the editor started from (nil = it no longer exists).
    case conflict(currentFingerprint: String?)
    /// The save looks destructive; retry with `allowDataLoss` after asking the user.
    case needsConfirmation([String])
}

/// All reads and writes inside one root folder (typically the local Google Drive mirror).
///
/// Safety rules for writes:
/// - content must parse as an Excalidraw scene,
/// - the file must still be the version the editor loaded (sha256), unless forced,
/// - obviously destructive saves (emptying a diagram, dropping image data) need confirmation,
/// - the previous version is copied to a local backup folder (outside the synced root),
/// - the new bytes go to a temp file, are fsynced, then swapped in atomically with
///   `replaceItemAt` under an NSFileCoordinator, so sync clients never see a partial file,
/// - the result is read back and compared.
public final class FileStore {
    public let root: URL
    public let backupRoot: URL
    public var maxBackupsPerFile = 20

    private let fm = FileManager.default

    public init(root: URL, backupRoot: URL) {
        self.root = root.standardizedFileURL
        self.backupRoot = backupRoot
    }

    public static func fingerprint(of data: Data) -> String {
        SHA256.hash(data: data).map { String(format: "%02x", $0) }.joined()
    }

    // MARK: Paths

    /// Maps a root-relative path ("" = root) to a URL, rejecting anything that could escape the root.
    public func resolve(_ rel: String) throws -> URL {
        if rel.isEmpty { return root }
        let parts = rel.split(separator: "/", omittingEmptySubsequences: false)
        guard !rel.hasPrefix("/"), !parts.contains(where: { $0.isEmpty || $0 == "." || $0 == ".." }) else {
            throw FileStoreError.badPath(rel)
        }
        return parts.reduce(root) { $0.appendingPathComponent(String($1)) }
    }

    /// The root-relative path of `url`, or nil if it is not inside the root.
    public func relativePath(of url: URL) -> String? {
        func real(_ u: URL) -> String { u.standardizedFileURL.resolvingSymlinksInPath().path }
        let base = real(root)
        let path = real(url)
        if path == base { return "" }
        guard path.hasPrefix(base + "/") else { return nil }
        return String(path.dropFirst(base.count + 1))
    }

    // MARK: Reading

    /// Sub-folders and .excalidraw files directly inside `rel`, folders first.
    public func list(_ rel: String) throws -> [Entry] {
        let dir = try resolve(rel)
        let keys: Set<URLResourceKey> = [.isDirectoryKey, .isPackageKey, .contentModificationDateKey]
        let urls = try fm.contentsOfDirectory(at: dir, includingPropertiesForKeys: Array(keys),
                                              options: [.skipsHiddenFiles])
        let entries: [Entry] = urls.compactMap { url in
            // Resolve symlinks (Drive shortcuts can show up as links) to learn what they point at.
            let target = url.resolvingSymlinksInPath()
            let v = try? target.resourceValues(forKeys: keys)
            let name = url.lastPathComponent
            let childRel = rel.isEmpty ? name : "\(rel)/\(name)"
            let modified = v?.contentModificationDate ?? .distantPast
            if v?.isDirectory == true && v?.isPackage != true {
                return Entry(name: name, path: childRel, isDirectory: true, modified: modified)
            }
            if name.lowercased().hasSuffix(".excalidraw") {
                return Entry(name: name, path: childRel, isDirectory: false, modified: modified)
            }
            return nil
        }
        return entries.sorted {
            $0.isDirectory != $1.isDirectory
                ? $0.isDirectory
                : $0.name.localizedStandardCompare($1.name) == .orderedAscending
        }
    }

    public func read(_ rel: String) throws -> (data: Data, fingerprint: String) {
        let url = try resolve(rel)
        let data = try coordinate(reading: url) { try Data(contentsOf: $0) }
        return (data, Self.fingerprint(of: data))
    }

    /// sha256 of the file's current bytes, or nil if it doesn't exist.
    public func fingerprint(_ rel: String) throws -> String? {
        let url = try resolve(rel)
        guard fm.fileExists(atPath: url.path) else { return nil }
        return try read(rel).fingerprint
    }

    public func exists(_ rel: String) throws -> Bool {
        fm.fileExists(atPath: try resolve(rel).path)
    }

    // MARK: Writing

    /// Saves a diagram. `expected` is the fingerprint the editor loaded (nil = creating a new file).
    public func save(_ rel: String, data: Data, expected: String?,
                     force: Bool = false, allowDataLoss: Bool = false) throws -> SaveOutcome {
        guard rel.lowercased().hasSuffix(".excalidraw") else { throw FileStoreError.notADiagram(rel) }
        let newScene = try SceneCheck.validate(data)
        let url = try resolve(rel)
        try requireParent(of: url, rel: rel)

        return try coordinate(writing: url) { url in
            var backup: URL?
            if fm.fileExists(atPath: url.path) {
                let existing = try Data(contentsOf: url)
                let current = Self.fingerprint(of: existing)
                if current != expected && !force { return .conflict(currentFingerprint: current) }
                if !allowDataLoss, let oldScene = try? SceneCheck.validate(existing) {
                    let problems = SceneCheck.lossProblems(old: oldScene, new: newScene)
                    if !problems.isEmpty { return .needsConfirmation(problems) }
                }
                if existing == data { return .saved(fingerprint: current, backup: nil) }
                backup = try makeBackup(of: existing, rel: rel)
                try atomicWrite(data, to: url, replacing: true)
            } else {
                if expected != nil && !force { return .conflict(currentFingerprint: nil) }
                try atomicWrite(data, to: url, replacing: false)
            }
            guard try Data(contentsOf: url) == data else { throw FileStoreError.verifyFailed(rel) }
            return .saved(fingerprint: Self.fingerprint(of: data), backup: backup)
        }
    }

    /// Writes `<name>.png` next to `<name>.excalidraw`. Returns the PNG's relative path.
    @discardableResult
    public func writePNG(besides rel: String, png: Data) throws -> String {
        guard rel.lowercased().hasSuffix(".excalidraw") else { throw FileStoreError.notADiagram(rel) }
        guard png.starts(with: [0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A]) else { throw FileStoreError.notAPNG }
        let pngRel = String(rel.dropLast(".excalidraw".count)) + ".png"
        let url = try resolve(pngRel)
        try requireParent(of: url, rel: pngRel)
        try coordinate(writing: url) { url in
            try atomicWrite(png, to: url, replacing: fm.fileExists(atPath: url.path))
        }
        return pngRel
    }

    // MARK: Internals

    private func requireParent(of url: URL, rel: String) throws {
        var isDir: ObjCBool = false
        let parent = url.deletingLastPathComponent()
        guard fm.fileExists(atPath: parent.path, isDirectory: &isDir), isDir.boolValue else {
            throw FileStoreError.missingFolder((rel as NSString).deletingLastPathComponent)
        }
    }

    private func atomicWrite(_ data: Data, to url: URL, replacing: Bool) throws {
        let tmpDir = try fm.url(for: .itemReplacementDirectory, in: .userDomainMask,
                                appropriateFor: url, create: true)
        defer { try? fm.removeItem(at: tmpDir) }
        let tmp = tmpDir.appendingPathComponent(url.lastPathComponent)
        guard fm.createFile(atPath: tmp.path, contents: nil) else { throw CocoaError(.fileWriteUnknown) }
        let handle = try FileHandle(forWritingTo: tmp)
        try handle.write(contentsOf: data)
        try handle.synchronize()
        try handle.close()
        if replacing {
            _ = try fm.replaceItemAt(url, withItemAt: tmp)
        } else {
            try fm.moveItem(at: tmp, to: url)
        }
    }

    /// Copies the version about to be replaced to <backupRoot>/<rel>/<timestamp>.excalidraw and prunes old ones.
    private func makeBackup(of data: Data, rel: String) throws -> URL {
        let dir = rel.split(separator: "/").reduce(backupRoot) { $0.appendingPathComponent(String($1)) }
        try fm.createDirectory(at: dir, withIntermediateDirectories: true)
        let stamp = Self.stampFormatter.string(from: Date())
        var url = dir.appendingPathComponent("\(stamp).excalidraw")
        var n = 1
        while fm.fileExists(atPath: url.path) {
            n += 1
            url = dir.appendingPathComponent("\(stamp)-\(n).excalidraw")
        }
        try data.write(to: url, options: .atomic)

        let old = (try? fm.contentsOfDirectory(at: dir, includingPropertiesForKeys: nil))?
            .filter { $0.pathExtension == "excalidraw" }
            .sorted { $0.lastPathComponent > $1.lastPathComponent } ?? []
        for stale in old.dropFirst(maxBackupsPerFile) { try? fm.removeItem(at: stale) }
        return url
    }

    private static let stampFormatter: DateFormatter = {
        let f = DateFormatter()
        f.locale = Locale(identifier: "en_US_POSIX")
        f.dateFormat = "yyyyMMdd-HHmmss-SSS"
        return f
    }()

    // NSFileCoordinator makes File Provider clients (Google Drive) wait until we're done,
    // so they never read or upload a half-written file.
    private func coordinate<T>(reading url: URL, _ body: (URL) throws -> T) throws -> T {
        var result: Result<T, Error>?
        var coordError: NSError?
        NSFileCoordinator(filePresenter: nil).coordinate(readingItemAt: url, options: [], error: &coordError) { url in
            result = Result { try body(url) }
        }
        return try unwrap(result, coordError)
    }

    private func coordinate<T>(writing url: URL, _ body: (URL) throws -> T) throws -> T {
        var result: Result<T, Error>?
        var coordError: NSError?
        NSFileCoordinator(filePresenter: nil).coordinate(writingItemAt: url, options: .forReplacing,
                                                         error: &coordError) { url in
            result = Result { try body(url) }
        }
        return try unwrap(result, coordError)
    }

    private func unwrap<T>(_ result: Result<T, Error>?, _ coordError: NSError?) throws -> T {
        if let coordError { throw coordError }
        guard let result else { throw CocoaError(.fileReadUnknown) }
        return try result.get()
    }
}
