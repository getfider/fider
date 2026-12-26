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

const renderWith = (fider: ReturnType<typeof setup>, countPerStatus: { [key: string]: number }) =>
  render(
    <FiderContext.Provider value={fider}>
      <FreePlanLimitNotice countPerStatus={countPerStatus} />
    </FiderContext.Provider>
  ).container

const shown = (c: HTMLElement) => c.querySelector(".c-message") !== null

describe("<FreePlanLimitNotice />", () => {
  test("shows to admins of a free site with 250+ posts", () => {
    expect(shown(renderWith(setup(), { open: 200, completed: 50 }))).toBe(true)
  })

  test("ignores deleted posts", () => {
    expect(shown(renderWith(setup(), { open: 249, deleted: 100 }))).toBe(false)
  })

  test("hidden for non-admins, Pro sites and when billing is off", () => {
    const counts = { open: 300 }
    expect(shown(renderWith(setup({ isAdministrator: false }), counts))).toBe(false)
    expect(shown(renderWith(setup({ isPro: true }), counts))).toBe(false)
    expect(shown(renderWith(setup({ isBillingEnabled: false }), counts))).toBe(false)
  })
})
