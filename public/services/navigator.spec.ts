import { appPath, resolveHref } from "./navigator"
import { Fider } from "./fider"

beforeAll(() => {
  // Fider is usually initialized from a <script id="server-data"> element
  // injected by the SSR renderer. Tests have no such element, so we
  // initialize with an empty props/settings object and mutate baseURL per
  // test via the helper below.
  Fider.initialize({ settings: { baseURL: "" }, props: {} })
})

// Helper: configure Fider's baseURL for the duration of a test.
function withBaseURL(baseURL: string, fn: () => void) {
  const original = Fider.settings.baseURL
  Fider.settings.baseURL = baseURL
  try {
    fn()
  } finally {
    Fider.settings.baseURL = original
  }
}

describe("resolveHref", () => {
  describe("when hosted at the domain root", () => {
    test("returns root-relative paths unchanged", () => {
      withBaseURL("https://example.com", () => {
        expect(resolveHref("/posts/1")).toBe("/posts/1")
        expect(resolveHref("/signin")).toBe("/signin")
        expect(resolveHref("/")).toBe("/")
      })
    })
  })

  describe("when hosted under a sub-path", () => {
    test("prepends the sub-path to root-relative paths", () => {
      withBaseURL("https://example.com/feedback", () => {
        expect(resolveHref("/posts/1")).toBe("/feedback/posts/1")
        expect(resolveHref("/signin")).toBe("/feedback/signin")
      })
    })

    test("prefixes app routes that look like the sub-path", () => {
      withBaseURL("https://example.com/api", () => {
        expect(resolveHref("/api/v1/posts/1")).toBe("/api/api/v1/posts/1")
        expect(resolveHref("/api")).toBe("/api/api")
      })
    })
  })

  describe("passes through non-root-relative hrefs unchanged", () => {
    test.each([
      ["absolute URL", "https://external.example/page"],
      ["fragment", "#section"],
      ["mailto", "mailto:foo@example.com"],
      ["empty string", ""],
      ["relative path", "posts/1"],
    ])("%s", (_label, href) => {
      withBaseURL("https://example.com/feedback", () => {
        expect(resolveHref(href)).toBe(href)
      })
    })
  })

  test("returns the input unchanged when baseURL is malformed", () => {
    withBaseURL("not a url", () => {
      expect(resolveHref("/posts/1")).toBe("/posts/1")
    })
  })
})

describe("appPath", () => {
  test("returns browser paths unchanged at the domain root", () => {
    withBaseURL("https://example.com", () => {
      expect(appPath("/")).toBe("/")
      expect(appPath("/api/v1/posts")).toBe("/api/v1/posts")
    })
  })

  test("removes the sub-path once", () => {
    withBaseURL("https://example.com/api", () => {
      expect(appPath("/api")).toBe("/")
      expect(appPath("/api/")).toBe("/")
      expect(appPath("/api/posts/1")).toBe("/posts/1")
      expect(appPath("/api/api/v1/posts/1")).toBe("/api/v1/posts/1")
      expect(appPath("/apiary")).toBe("/apiary")
    })
  })
})
