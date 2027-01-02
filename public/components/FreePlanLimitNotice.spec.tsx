import React from "react"
import { render } from "@testing-library/react"
import { Fider, FiderContext } from "@fider/services"
import { FreePlanLimitNotice } from "./FreePlanLimitNotice"

const setup = (opts: { isAdministrator?: boolean; isPro?: boolean; isBillingEnabled?: boolean } = {}) =>
  Fider.initialize({
    settings: { environment: "development", oauth: [], isBillingEnabled: opts.isBillingEnabled ?? true },
    tenant: { isPro: opts.isPro ?? false },
    user: { name: "Jon Snow", isAdministrator: opts.isAdministrator ?? true },
  })

const renderWith = (fider: ReturnType<typeof setup>, totalPosts: number) =>
  render(
    <FiderContext.Provider value={fider}>
      <FreePlanLimitNotice totalPosts={totalPosts} />
    </FiderContext.Provider>
  ).container

const shown = (c: HTMLElement) => c.querySelector(".c-message") !== null

describe("<FreePlanLimitNotice />", () => {
  test("shows to admins of a free site with 250+ posts", () => {
    expect(shown(renderWith(setup(), 250))).toBe(true)
  })

  test("hidden below 250 posts", () => {
    expect(shown(renderWith(setup(), 249))).toBe(false)
  })

  test("hidden for non-admins, Pro sites and when billing is off", () => {
    expect(shown(renderWith(setup({ isAdministrator: false }), 300))).toBe(false)
    expect(shown(renderWith(setup({ isPro: true }), 300))).toBe(false)
    expect(shown(renderWith(setup({ isBillingEnabled: false }), 300))).toBe(false)
  })
})
