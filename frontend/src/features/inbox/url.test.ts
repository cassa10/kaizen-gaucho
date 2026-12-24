import { describe, expect, it } from "vitest";
import { urlFromTitle } from "./url";

const wiki = "https://es.wikipedia.org/wiki/Mate_(infusión)";

describe("urlFromTitle", () => {
  it.each([
    ["Llamar al contador", ""],
    ["Leer https://example.com/a", "https://example.com/a"],
    ["HTTPS://Example.com/A ahora", "HTTPS://Example.com/A"],
    ["http://a.test y https://b.test", "http://a.test"],
    ["Ver https://example.com/a?x=1&y=2#z", "https://example.com/a?x=1&y=2#z"],
    ["Ver https://example.com/a.", "https://example.com/a"],
    ["¿Viste https://example.com/a?!", "https://example.com/a"],
    ["Leer https://example.com/a…", "https://example.com/a"],
    ["https://example.com/a, b; c", "https://example.com/a"],
    ["'https://example.com/a':", "https://example.com/a"],
    ["<https://example.com/a>", "https://example.com/a"],
    ['"https://example.com/a"', "https://example.com/a"],
    ["«https://example.com/a»", "https://example.com/a"],
    [`Sobre el mate: ${wiki}`, wiki],
    [`(ver ${wiki}).`, wiki],
    ["(https://example.com/a)", "https://example.com/a"],
    ["[https://example.com/a]", "https://example.com/a"],
    ["https://example.com/a[1]", "https://example.com/a[1]"],
    ["ftp://example.com/a", ""],
    ["www.example.com", ""],
    ["https://.", ""],
    ["https:///sin-host", ""],
    ["https://example.com/100%", ""],
    [`https://example.com/${"a".repeat(2048)}`, ""],
  ])("de %j saca %j", (title, url) => {
    expect(urlFromTitle(title)).toBe(url);
  });
});
