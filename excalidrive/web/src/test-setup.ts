// jsdom has no canvas; Excalidraw touches a 2D context at import time.
if (typeof HTMLCanvasElement !== "undefined") {
  const ctx: Record<string, unknown> = { filter: "none", font: "", canvas: null };
  const fake = new Proxy(ctx, {
    get: (t, k: string) =>
      k in t ? t[k] : k === "measureText" ? () => ({ width: 10 }) : () => undefined,
    set: (t, k: string, v) => ((t[k] = v), true),
  });
  HTMLCanvasElement.prototype.getContext = (() => fake) as never;
}
