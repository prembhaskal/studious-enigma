import Foundation

/// Sanity checks on .excalidraw JSON, run before anything is written to disk.
public enum SceneCheck {
    public typealias Scene = [String: Any]

    /// Parses and minimally validates a scene. Throws if it isn't one.
    public static func validate(_ data: Data) throws -> Scene {
        guard let obj = try? JSONSerialization.jsonObject(with: data),
              let scene = obj as? Scene,
              scene["type"] as? String == "excalidraw",
              scene["elements"] is [Any]
        else { throw FileStoreError.notAScene }
        return scene
    }

    /// Ways in which replacing `old` with `new` would lose data the user probably didn't mean to lose.
    public static func lossProblems(old: Scene, new: Scene) -> [String] {
        var problems: [String] = []

        let oldCount = liveElements(old).count
        let newElements = liveElements(new)
        if newElements.isEmpty && oldCount > 0 {
            problems.append("The diagram would be emptied (the file on disk has \(oldCount) elements).")
        }

        // An image element whose bytes exist on disk but are missing from the new payload
        // would render as a broken image forever after this save.
        let oldFiles = old["files"] as? [String: Any] ?? [:]
        let newFiles = new["files"] as? [String: Any] ?? [:]
        let lostImages = newElements.filter { el in
            guard el["type"] as? String == "image", let id = el["fileId"] as? String else { return false }
            return !hasData(newFiles[id]) && hasData(oldFiles[id])
        }
        if !lostImages.isEmpty {
            problems.append("\(lostImages.count) embedded image(s) would lose their image data.")
        }
        return problems
    }

    private static func liveElements(_ scene: Scene) -> [[String: Any]] {
        (scene["elements"] as? [[String: Any]] ?? []).filter { ($0["isDeleted"] as? Bool) != true }
    }

    private static func hasData(_ file: Any?) -> Bool {
        guard let f = file as? [String: Any], let url = f["dataURL"] as? String else { return false }
        return !url.isEmpty
    }
}
