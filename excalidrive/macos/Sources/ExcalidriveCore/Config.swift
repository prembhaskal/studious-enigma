import Foundation

/// User config, kept outside the repo: ~/.config/excalidrive/config
///
///     # Folder to browse on startup (~ is expanded)
///     ROOT=~/Google Drive/My Drive/excalidraw
///
/// Format: KEY=value lines; blank lines and # comments are ignored; values may be quoted.
public struct Config: Equatable {
    public var root: URL?

    public static let defaultFile = FileManager.default.homeDirectoryForCurrentUser
        .appendingPathComponent(".config/excalidrive/config")

    public static func load(from file: URL = defaultFile,
                            home: String = NSHomeDirectory()) -> Config {
        guard let text = try? String(contentsOf: file, encoding: .utf8) else { return Config() }
        return parse(text, home: home)
    }

    public static func parse(_ text: String, home: String = NSHomeDirectory()) -> Config {
        var values: [String: String] = [:]
        for raw in text.split(whereSeparator: \.isNewline) {
            let line = raw.trimmingCharacters(in: .whitespaces)
            guard !line.isEmpty, !line.hasPrefix("#"), let eq = line.firstIndex(of: "=") else { continue }
            let key = line[..<eq].trimmingCharacters(in: .whitespaces).uppercased()
            var value = line[line.index(after: eq)...].trimmingCharacters(in: .whitespaces)
            if value.count >= 2, let q = value.first, q == "\"" || q == "'", value.last == q {
                value = String(value.dropFirst().dropLast())
            }
            values[key] = value
        }
        var config = Config()
        if let root = values["ROOT"], !root.isEmpty {
            let expanded = root == "~" ? home : root.hasPrefix("~/") ? home + root.dropFirst() : root
            config.root = URL(fileURLWithPath: expanded)
        }
        return config
    }
}
