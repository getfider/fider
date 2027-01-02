import React from "react"
import { fireEvent, render, screen } from "@testing-library/react"
import { Fider, http } from "@fider/services"
import { FiderContext } from "@fider/services/fider"
import { SignInPage } from "./SignIn.page"

// Stands in for the real control: only the two ways out of the sign in page matter here
jest.mock("@fider/components", () => ({
  TenantLogo: (): null => null,
  LegalNotice: (): null => null,
  SignInControl: (props: { onCodeVerified: () => void; redirectTo: string }) => (
    <button data-oauth-redirect={props.redirectTo} onClick={props.onCodeVerified}>
      verify
    </button>
  ),
}))

const originalLocation = window.location

const visit = (url: string) => {
  const { href, pathname, search } = new URL(url)
  Object.defineProperty(window, "location", { configurable: true, writable: true, value: { href, pathname, search } })
}

// Runs an expired session through http.ts and returns the sign in URL it sends the browser to
const expireSessionAt = async (url: string): Promise<string> => {
  visit(url)
  window.fetch = jest.fn().mockResolvedValue({ status: 401, json: async () => ({}) })
  http.get("/api/v1/posts") // never resolves while navigating away
  await new Promise((resolve) => setTimeout(resolve, 0))
  return new URL(window.location.href, url).href
}

beforeAll(() => {
  delete (window as any).location
})

afterAll(() => {
  Object.defineProperty(window, "location", { configurable: true, writable: true, value: originalLocation })
})

describe("return path after an expired session", () => {
  test.each([
    ["domain root", "https://example.com", "/posts/1/hello"],
    ["sub-path", "https://example.com/feedback", "/posts/1/hello"],
    ["sub-path that looks like an app route", "https://example.com/api", "/api/v1/posts"],
  ])("%s", async (_label, baseURL, route) => {
    const page = `${baseURL}${route}?query=a%26b&view=recent`
    const fider = Fider.initialize({ settings: { baseURL }, tenant: { name: "Demo", isPrivate: true }, user: { name: "Jon Snow" }, props: {} })

    const signInURL = await expireSessionAt(page)
    expect(signInURL).toBe(`${baseURL}/signin?redirect=${encodeURIComponent(`${route}?query=a%26b&view=recent`)}`)

    visit(signInURL)
    render(
      <FiderContext.Provider value={fider}>
        <SignInPage />
      </FiderContext.Provider>
    )
    const control = screen.getByText("verify")
    expect(control).toHaveAttribute("data-oauth-redirect", page)

    fireEvent.click(control)
    expect(window.location.href).toBe(page)
  })
})
