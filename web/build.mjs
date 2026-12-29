// Bundles src/main.tsx into dist/editor.js (one file, CSS-in-JS included).
import * as esbuild from "esbuild";

const options = {
  entryPoints: ["src/main.tsx"],
  outfile: "dist/editor.js",
  bundle: true,
  format: "esm",
  target: "es2020",
  minify: true,
  legalComments: "none",
  define: { "process.env.NODE_ENV": '"production"' },
  logLevel: "info",
};

if (process.argv.includes("--watch")) {
  const ctx = await esbuild.context({ ...options, minify: false, sourcemap: "inline" });
  await ctx.watch();
} else {
  await esbuild.build(options);
}
