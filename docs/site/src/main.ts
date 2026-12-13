import { join, normalize } from "node:path";
import { platformScript } from "./platform";
import { contentType } from "./content-type";

const root = join(import.meta.dir, "../build/client");
const security = {
  "x-content-type-options": "nosniff",
  "referrer-policy": "strict-origin-when-cross-origin",
  "x-frame-options": "DENY",
};

async function file(path: string, status = 200, brotli = false): Promise<Response | null> {
  const full = normalize(join(root, path));
  if (!full.startsWith(root + "/")) return null;
  const packed = brotli && path.endsWith(".wasm") ? Bun.file(`${full}.br`) : null;
  const f = packed && (await packed.exists()) ? packed : Bun.file(full);
  if (!(await f.exists())) return null;
  const cache = path.startsWith("/assets/") ? "public, max-age=31536000, immutable" : "public, max-age=0, must-revalidate";
  const type = contentType(full) ?? (path === "/api/search" ? "application/json; charset=utf-8" : path === "/install" ? "text/plain; charset=utf-8" : f.type);
  const body = path === "/platform.js" ? platformScript(await f.text(), process.env.VXC_CHRISTMAS) : f;
  return new Response(body, { status, headers: { ...security, "cache-control": cache, "content-type": type, ...(f === packed ? { "content-encoding": "br", vary: "accept-encoding" } : {}) } });
}

const repo = "https://github.com/versatile-sh/vxc";

/** The page the go command reads for ?go-get=1: every path under vxc.versatile.sh resolves to the repository. */
export const goGet = `<!doctype html>
<html><head><meta charset="utf-8">
<meta name="go-import" content="vxc.versatile.sh git ${repo}">
<meta name="go-source" content="vxc.versatile.sh ${repo} ${repo}/tree/main{/dir} ${repo}/blob/main{/dir}/{file}#L{line}">
</head><body>go install vxc.versatile.sh/cmd/vxc@latest · <a href="${repo}">${repo}</a></body></html>
`;

export async function handle(req: Request): Promise<Response> {
  const url = new URL(req.url);
  const path = decodeURIComponent(url.pathname);
  if (path === "/up") return new Response("ok");
  if (url.searchParams.get("go-get") === "1" && (req.method === "GET" || req.method === "HEAD")) {
    return new Response(goGet, { headers: { ...security, "cache-control": "public, max-age=3600", "content-type": "text/html; charset=utf-8" } });
  }
  if (req.method !== "GET" && req.method !== "HEAD") return new Response("Method not allowed", { status: 405 });
  if (path === "/docs" || path === "/pt-br/docs") return Response.redirect(new URL(`${path}/guide`, req.url).href, 301);
  if (path.length > 1 && path.endsWith("/")) return Response.redirect(new URL(path.replace(/\/+$/, ""), req.url).href, 301);
  return (
    (await file(path, 200, /\bbr\b/.test(req.headers.get("accept-encoding") ?? ""))) ??
    (await file(`${path}/index.html`)) ??
    (await file("/__spa-fallback.html", 404)) ??
    new Response("Not found", { status: 404 })
  );
}

if (import.meta.main) {
  const server = Bun.serve({ port: Number(process.env.PORT || 3000), fetch: handle });
  console.log(`vxc site on :${server.port}`);
}
