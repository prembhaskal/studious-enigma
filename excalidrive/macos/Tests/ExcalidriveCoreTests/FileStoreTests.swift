import XCTest
@testable import ExcalidriveCore

final class FileStoreTests: XCTestCase {
    var tmp: URL!
    var root: URL!
    var store: FileStore!

    override func setUpWithError() throws {
        tmp = FileManager.default.temporaryDirectory.appendingPathComponent("excalidrive-tests-\(UUID().uuidString)")
        root = tmp.appendingPathComponent("My Drive")
        try FileManager.default.createDirectory(at: root, withIntermediateDirectories: true)
        store = FileStore(root: root, backupRoot: tmp.appendingPathComponent("backups"))
    }

    override func tearDownWithError() throws {
        try? FileManager.default.removeItem(at: tmp)
    }

    // MARK: helpers

    func scene(_ elements: [[String: Any]] = [FileStoreTests.rect("r1")], files: [String: Any] = [:]) -> Data {
        try! JSONSerialization.data(withJSONObject: [
            "type": "excalidraw", "version": 2, "source": "test",
            "elements": elements, "appState": [:], "files": files,
        ], options: [.sortedKeys])
    }

    static func rect(_ id: String, deleted: Bool = false) -> [String: Any] {
        ["id": id, "type": "rectangle", "isDeleted": deleted]
    }

    static func image(_ id: String, fileId: String) -> [String: Any] {
        ["id": id, "type": "image", "fileId": fileId, "isDeleted": false]
    }

    func disk(_ rel: String) throws -> Data { try Data(contentsOf: root.appendingPathComponent(rel)) }

    func create(_ rel: String, _ data: Data) throws -> String {
        guard case .saved(let fp, _) = try store.save(rel, data: data, expected: nil) else {
            XCTFail("create failed"); return ""
        }
        return fp
    }

    // MARK: paths

    func testResolveRejectsEscapes() {
        for bad in ["../x.excalidraw", "a/../../x", "/etc/passwd", "a//b", "./a", "a/."] {
            XCTAssertThrowsError(try store.resolve(bad), bad)
        }
        XCTAssertEqual(try store.resolve(""), root.standardizedFileURL)
        XCTAssertEqual(try store.resolve("a/b.excalidraw").path, root.appendingPathComponent("a/b.excalidraw").path)
    }

    func testRelativePath() {
        XCTAssertEqual(store.relativePath(of: root), "")
        XCTAssertEqual(store.relativePath(of: root.appendingPathComponent("x/y.excalidraw")), "x/y.excalidraw")
        XCTAssertNil(store.relativePath(of: tmp.appendingPathComponent("elsewhere.excalidraw")))
        XCTAssertNil(store.relativePath(of: tmp.appendingPathComponent("My Drive2/x.excalidraw")))
    }

    func testListShowsFoldersThenDiagramsOnly() throws {
        let fm = FileManager.default
        try fm.createDirectory(at: root.appendingPathComponent("zeta"), withIntermediateDirectories: true)
        try fm.createDirectory(at: root.appendingPathComponent("Alpha"), withIntermediateDirectories: true)
        try fm.createDirectory(at: root.appendingPathComponent(".hidden"), withIntermediateDirectories: true)
        for name in ["b.excalidraw", "A.excalidraw", "notes.txt", "b.png", ".x.excalidraw"] {
            try Data("{}".utf8).write(to: root.appendingPathComponent(name))
        }
        let entries = try store.list("")
        XCTAssertEqual(entries.map(\.name), ["Alpha", "zeta", "A.excalidraw", "b.excalidraw"])
        XCTAssertEqual(entries.map(\.isDirectory), [true, true, false, false])
        XCTAssertEqual(try store.list("Alpha"), [])
        XCTAssertEqual(entries.first?.path, "Alpha")
    }

    // MARK: save

    func testCreateThenRefuseToCreateOverExisting() throws {
        let fp = try create("d.excalidraw", scene())
        XCTAssertEqual(fp, FileStore.fingerprint(of: scene()))
        XCTAssertEqual(try store.save("d.excalidraw", data: scene([]), expected: nil), .conflict(currentFingerprint: fp))
        XCTAssertEqual(try disk("d.excalidraw"), scene())
    }

    func testSaveOverExpectedVersionKeepsBackup() throws {
        let v1 = scene([Self.rect("r1")])
        let v2 = scene([Self.rect("r1"), Self.rect("r2")])
        let fp1 = try create("d.excalidraw", v1)

        guard case .saved(let fp2, let backup?) = try store.save("d.excalidraw", data: v2, expected: fp1) else {
            return XCTFail("expected save with backup")
        }
        XCTAssertEqual(fp2, FileStore.fingerprint(of: v2))
        XCTAssertEqual(try disk("d.excalidraw"), v2)
        XCTAssertEqual(try Data(contentsOf: backup), v1)
        XCTAssertFalse(backup.path.hasPrefix(root.path), "backups must live outside the synced folder")
    }

    func testStaleVersionIsAConflictAndLeavesFileAlone() throws {
        let fp1 = try create("d.excalidraw", scene([Self.rect("a")]))
        // Someone else (Drive sync) changes the file.
        let remote = scene([Self.rect("remote")])
        try remote.write(to: root.appendingPathComponent("d.excalidraw"))

        let mine = scene([Self.rect("mine")])
        XCTAssertEqual(try store.save("d.excalidraw", data: mine, expected: fp1),
                       .conflict(currentFingerprint: FileStore.fingerprint(of: remote)))
        XCTAssertEqual(try disk("d.excalidraw"), remote)

        guard case .saved = try store.save("d.excalidraw", data: mine, expected: fp1, force: true) else {
            return XCTFail("force should overwrite")
        }
        XCTAssertEqual(try disk("d.excalidraw"), mine)
    }

    func testDeletedFileIsAConflict() throws {
        let fp = try create("d.excalidraw", scene())
        try FileManager.default.removeItem(at: root.appendingPathComponent("d.excalidraw"))
        XCTAssertEqual(try store.save("d.excalidraw", data: scene(), expected: fp), .conflict(currentFingerprint: nil))
        XCTAssertFalse(try store.exists("d.excalidraw"))
        guard case .saved = try store.save("d.excalidraw", data: scene(), expected: fp, force: true) else {
            return XCTFail("force should recreate")
        }
        XCTAssertTrue(try store.exists("d.excalidraw"))
    }

    func testRejectsNonScenesWithoutTouchingDisk() throws {
        let fp = try create("d.excalidraw", scene())
        for bad in ["", "{", "[]", #"{"type":"excalidrawlib","elements":[]}"#, #"{"type":"excalidraw"}"#] {
            XCTAssertThrowsError(try store.save("d.excalidraw", data: Data(bad.utf8), expected: fp, force: true)) {
                XCTAssertEqual($0 as? FileStoreError, .notAScene)
            }
        }
        XCTAssertEqual(try disk("d.excalidraw"), scene())
        XCTAssertThrowsError(try store.save("d.json", data: scene(), expected: nil))
        XCTAssertThrowsError(try store.save("missing/d.excalidraw", data: scene(), expected: nil)) {
            XCTAssertEqual($0 as? FileStoreError, .missingFolder("missing"))
        }
    }

    func testEmptyingADiagramNeedsConfirmation() throws {
        let fp = try create("d.excalidraw", scene([Self.rect("a"), Self.rect("b")]))
        let empty = scene([Self.rect("a", deleted: true)])
        guard case .needsConfirmation(let problems) = try store.save("d.excalidraw", data: empty, expected: fp) else {
            return XCTFail("expected confirmation")
        }
        XCTAssertEqual(problems.count, 1)
        XCTAssertTrue(problems[0].contains("emptied"))
        guard case .saved = try store.save("d.excalidraw", data: empty, expected: fp, allowDataLoss: true) else {
            return XCTFail("allowDataLoss should save")
        }
        // A brand-new empty diagram is fine.
        _ = try create("new.excalidraw", scene([]))
    }

    func testDroppingImageDataNeedsConfirmation() throws {
        let file: [String: Any] = ["id": "f1", "mimeType": "image/png", "dataURL": "data:image/png;base64,AAAA"]
        let withImage = scene([Self.image("i1", fileId: "f1")], files: ["f1": file])
        let fp = try create("d.excalidraw", withImage)

        let lost = scene([Self.image("i1", fileId: "f1")], files: [:])
        guard case .needsConfirmation(let problems) = try store.save("d.excalidraw", data: lost, expected: fp) else {
            return XCTFail("expected confirmation")
        }
        XCTAssertTrue(problems[0].contains("image"))

        // Deleting the image element itself is a normal edit.
        let removed = scene([Self.rect("r")], files: [:])
        guard case .saved = try store.save("d.excalidraw", data: removed, expected: fp) else {
            return XCTFail("removing an image is allowed")
        }
    }

    func testIdenticalSaveIsANoOp() throws {
        let fp = try create("d.excalidraw", scene())
        XCTAssertEqual(try store.save("d.excalidraw", data: scene(), expected: fp), .saved(fingerprint: fp, backup: nil))
    }

    func testBackupsArePruned() throws {
        store.maxBackupsPerFile = 3
        var fp = try create("d.excalidraw", scene([]))
        for i in 0..<6 {
            guard case .saved(let next, _) = try store.save(
                "d.excalidraw", data: scene([Self.rect("r\(i)")]), expected: fp, allowDataLoss: true)
            else { return XCTFail("save \(i)") }
            fp = next
        }
        let dir = tmp.appendingPathComponent("backups/d.excalidraw")
        XCTAssertEqual(try FileManager.default.contentsOfDirectory(atPath: dir.path).count, 3)
    }

    func testSavesIntoSubfoldersAndBacksUpPerPath() throws {
        try FileManager.default.createDirectory(at: root.appendingPathComponent("team/arch"), withIntermediateDirectories: true)
        let fp = try create("team/arch/flow.excalidraw", scene([Self.rect("a")]))
        guard case .saved(_, let backup?) = try store.save(
            "team/arch/flow.excalidraw", data: scene([Self.rect("b")]), expected: fp) else {
            return XCTFail("save")
        }
        XCTAssertTrue(backup.path.contains("backups/team/arch/flow.excalidraw/"))
        XCTAssertEqual(try store.read("team/arch/flow.excalidraw").data, scene([Self.rect("b")]))
        XCTAssertEqual(try store.fingerprint("team/arch/flow.excalidraw"), FileStore.fingerprint(of: scene([Self.rect("b")])))
        XCTAssertNil(try store.fingerprint("team/arch/nope.excalidraw"))
    }

    func testNoTempFilesLeftBehind() throws {
        let fp = try create("d.excalidraw", scene([]))
        _ = try store.save("d.excalidraw", data: scene(), expected: fp)
        let names = try FileManager.default.contentsOfDirectory(atPath: root.path)
        XCTAssertEqual(names, ["d.excalidraw"])
    }

    // MARK: PNG

    func testWritePNGBesideDiagram() throws {
        let png = Data([0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 1, 2, 3])
        XCTAssertEqual(try store.writePNG(besides: "d.excalidraw", png: png), "d.png")
        XCTAssertEqual(try disk("d.png"), png)
        let png2 = png + Data([4])
        try store.writePNG(besides: "d.excalidraw", png: png2)
        XCTAssertEqual(try disk("d.png"), png2)
        XCTAssertThrowsError(try store.writePNG(besides: "d.excalidraw", png: Data("nope".utf8)))
        XCTAssertThrowsError(try store.writePNG(besides: "d.txt", png: png))
    }

    // MARK: Drive discovery

    func testDriveLocatorPrefersPlainAccountFolder() throws {
        let cloud = tmp.appendingPathComponent("home/Library/CloudStorage")
        for name in ["GoogleDrive-me@x.com (16-08-24 10:09 AM)", "GoogleDrive-me@x.com", "iCloudDrive-iCloudDrive"] {
            try FileManager.default.createDirectory(
                at: cloud.appendingPathComponent(name).appendingPathComponent("My Drive"),
                withIntermediateDirectories: true)
        }
        XCTAssertEqual(DriveLocator.defaultRoot(home: tmp.appendingPathComponent("home"))?.path,
                       cloud.appendingPathComponent("GoogleDrive-me@x.com/My Drive").path)
        XCTAssertNil(DriveLocator.defaultRoot(home: tmp.appendingPathComponent("nobody")))
    }
}
