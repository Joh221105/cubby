// @vitest-environment happy-dom
// The desktop client against mocked Go bindings: what it passes to Go, and
// what it makes of the answers.
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { LibraryClient } from "./client";

const go = vi.hoisted(() => ({
  Status: vi.fn(),
  Apps: vi.fn(),
  Collections: vi.fn(),
  Uninstall: vi.fn(),
  Reclaimable: vi.fn(),
  FreeUpSpace: vi.fn(),
  DismissIncoming: vi.fn(),
  RetrySetup: vi.fn(),
  UpdateFromSource: vi.fn(),
  TakeOpenRequest: vi.fn(),
}));
const events = vi.hoisted(() => new Map<string, () => void>());

vi.mock("../../bindings/github.com/Joh221105/cubby/desktop", () => ({ LibraryService: go, GitHubService: {} }));
vi.mock("@wailsio/runtime", () => ({
  Browser: {},
  Clipboard: {},
  Events: {
    On: (name: string, listener: () => void) => {
      events.set(name, listener);
      return () => events.delete(name);
    },
  },
}));

let client: LibraryClient;

beforeEach(async () => {
  vi.resetAllMocks();
  vi.resetModules();
  // What tells the client it's in Cubby's window rather than a browser.
  vi.stubGlobal("webkit", { messageHandlers: { external: {} } });
  client = await (await import("./client")).getClient();
});

const goApp = {
  id: "dev.john.serve",
  name: "Serve",
  version: "1.0.0",
  summary: "",
  runtime: "node",
  status: "ready",
  favorite: false,
  collections: null,
  network: "",
  source: { kind: "folder", label: "", private: false },
  addedAt: 0,
  playTimeMs: 0,
  screenshots: null,
  accessLost: false,
};

describe("uninstalling", () => {
  it.each([true, false])("passes on whether to delete the data: %s", async (deleteData) => {
    go.Uninstall.mockResolvedValue({ app: { id: "dev.john.serve", name: "Serve", bytes: 42, dataDir: "/data" }, warning: "" });
    await client.uninstall("dev.john.serve", deleteData);
    expect(go.Uninstall.mock.calls).toEqual([["dev.john.serve", deleteData]]);
  });

  it("returns what was removed, and any warning", async () => {
    go.Uninstall.mockResolvedValue({ app: { id: "dev.john.serve", name: "Serve", bytes: 42, dataDir: "/data" }, warning: "a file is in use" });
    expect(await client.uninstall("dev.john.serve", false)).toEqual({
      name: "Serve",
      bytes: 42,
      dataDir: "/data",
      warning: "a file is in use",
    });
  });

  it("fails if Go does", async () => {
    go.Uninstall.mockRejectedValue(new Error("the app is running"));
    await expect(client.uninstall("dev.john.serve", false)).rejects.toThrow("the app is running");
  });
});

describe("apps", () => {
  const load = async (app: object) => {
    go.Status.mockResolvedValue({ dataDir: "/cubby", schemaVersion: 4 });
    go.Apps.mockResolvedValue([{ ...goApp, ...app }]);
    go.Collections.mockResolvedValue(null);
    return (await client.load()).apps[0];
  };

  it.each(["installing", "setup-failed"])("keep an incoming version that's %s", async (status) => {
    expect((await load({ incoming: { id: 7, version: "1.1.0", status } }))?.incoming).toEqual({ id: 7, version: "1.1.0", status });
  });

  it("have no incoming version unless Go says so", async () => {
    expect((await load({ incoming: null }))?.incoming).toBeUndefined();
    expect((await load({}))?.incoming).toBeUndefined();
  });

  it("keep the current version's fields when updated", async () => {
    go.UpdateFromSource.mockResolvedValue({
      canceled: false,
      error: "",
      import: { app: { ...goApp, incoming: { id: 7, version: "1.1.0", status: "installing" } }, unchanged: false, diagnostics: null },
    });
    expect(await client.updateFromSource("dev.john.serve")).toMatchObject({
      kind: "added",
      app: { version: "1.0.0", status: "ready", incoming: { version: "1.1.0" } },
    });
  });

  it("are retried and dismissed by id", async () => {
    await client.retrySetup("dev.john.serve");
    expect(go.RetrySetup.mock.calls).toEqual([["dev.john.serve"]]);
    expect(go.DismissIncoming).not.toHaveBeenCalled();
    await client.dismissIncoming("dev.john.serve");
    expect(go.DismissIncoming.mock.calls).toEqual([["dev.john.serve"]]);
    expect(go.RetrySetup).toHaveBeenCalledTimes(1);
  });
});

describe("freeing up space", () => {
  const item = { id: "version/1", kind: "version", label: "Serve 0.3.0", path: "/apps/serve", bytes: 9, appId: "dev.john.serve" };

  it("lists what would be removed", async () => {
    go.Reclaimable.mockResolvedValue({ items: [item], bytes: 9 });
    expect(await client.reclaimable()).toMatchObject({ items: [item], bytes: 9 });
    go.Reclaimable.mockResolvedValue({ items: null, bytes: 0 });
    expect(await client.reclaimable()).toEqual({ items: [], bytes: 0 });
  });

  it("removes only what's named, and returns what that did", async () => {
    go.FreeUpSpace.mockResolvedValue({ cleanup: { removed: { items: [item], bytes: 9 }, skipped: ["log/2"] }, error: "another is in use" });
    expect(await client.freeUpSpace(["version/1", "log/2", "log/3"])).toMatchObject({
      removed: { items: [item], bytes: 9 },
      skipped: ["log/2"],
      error: "another is in use",
    });
    expect(go.FreeUpSpace.mock.calls).toEqual([[["version/1", "log/2", "log/3"]]]);
    go.FreeUpSpace.mockResolvedValue({ cleanup: { removed: { items: null, bytes: 0 }, skipped: null }, error: "" });
    expect(await client.freeUpSpace([])).toEqual({ removed: { items: [], bytes: 0 }, skipped: [], error: "" });
  });
});

describe("open requests", () => {
  const first = { kind: "github", target: "john/serve" };
  const second = { kind: "file", target: "/a/notes.cubby" };

  it("are all taken, however many are waiting", async () => {
    const opened: unknown[] = [];
    go.TakeOpenRequest.mockResolvedValueOnce(first).mockResolvedValueOnce(second).mockResolvedValue(null);
    client.onOpen((r) => opened.push(r));
    await vi.waitFor(() => expect(opened).toEqual([first, second]));
  });

  it("are taken as they come", async () => {
    const opened: unknown[] = [];
    go.TakeOpenRequest.mockResolvedValue(null);
    const stop = client.onOpen((r) => opened.push(r));
    go.TakeOpenRequest.mockResolvedValueOnce(second);
    events.get("library:open")?.();
    await vi.waitFor(() => expect(opened).toEqual([second]));
    stop();
    expect(events.has("library:open")).toBe(false);
  });
});
