import React from "react"
import { render } from "@testing-library/react"
import { FiderContext } from "@fider/services"
import { fiderMock } from "@fider/services/testing"
import { FreePlanLimitNotice } from "./FreePlanLimitNotice"

const renderWith = (fider: ReturnType<typeof fiderMock.authenticated>) =>
  render(
    <FiderContext.Provider value={fider}>
      <FreePlanLimitNotice />
    </FiderContext.Provider>
  ).container

describe("<FreePlanLimitNotice />", () => {
  test("shows when the server flags the user", () => {
    const fider = fiderMock.authenticated()
    fider.session.user.isOverFreePlanLimit = true
    expect(renderWith(fider).querySelector(".c-message")).not.toBeNull()
  })

  test("renders nothing otherwise", () => {
    expect(renderWith(fiderMock.authenticated()).innerHTML).toBe("")
    expect(renderWith(fiderMock.notAuthenticated()).innerHTML).toBe("")
  })
})
