import React from "react"
import { render, screen } from "@testing-library/react"
import { Header } from "./Header"
import { FiderContext } from "@fider/services"
import { fiderMock } from "@fider/services/testing"

describe("<Header />", () => {
  it("gives the posts-feed button an accessible name when the feed is enabled", () => {
    const fider = fiderMock.notAuthenticated()
    fider.session.tenant.name = "Demo"
    fider.session.tenant.isFeedEnabled = true

    render(
      <FiderContext.Provider value={fider}>
        <Header />
      </FiderContext.Provider>
    )

    expect(screen.getByRole("button", { name: "Posts Feed" })).toBeInTheDocument()
  })
})
