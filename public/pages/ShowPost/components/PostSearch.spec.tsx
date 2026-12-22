import React from "react"
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react"
import { http, FiderContext } from "@fider/services"
import { fiderMock } from "@fider/services/testing"
import { PostSearch } from "./PostSearch"

describe("<PostSearch />", () => {
  let answers: Array<(result: any) => void>

  beforeEach(() => {
    jest.useFakeTimers()
    answers = []
    jest.spyOn(http, "get").mockImplementation(() => new Promise<any>((resolve) => answers.push(resolve)))
  })

  afterEach(() => {
    cleanup()
    jest.useRealTimers()
    jest.restoreAllMocks()
  })

  const search = async (value: string) => {
    fireEvent.change(screen.getByPlaceholderText("Search original post..."), { target: { value } })
    await act(async () => {
      jest.advanceTimersByTime(500)
    })
  }

  const answer = (index: number, title: string) =>
    act(async () => answers[index]({ ok: true, data: [{ id: index, number: index + 1, title, status: "open", votesCount: 0 }] }))

  test("ignores the answer for an old query", async () => {
    render(
      <FiderContext.Provider value={fiderMock.notAuthenticated()}>
        <PostSearch onChanged={jest.fn()} />
      </FiderContext.Provider>
    )
    await search("dark")
    await search("calendar")
    await answer(1, "New result")
    await answer(0, "Old result")
    expect(screen.queryByText("New result")).not.toBeNull()
    expect(screen.queryByText("Old result")).toBeNull()
  })

  test("removes the old results when the query is cleared", async () => {
    render(
      <FiderContext.Provider value={fiderMock.notAuthenticated()}>
        <PostSearch onChanged={jest.fn()} />
      </FiderContext.Provider>
    )
    await search("dark")
    await answer(0, "Old result")
    await search("")
    expect(screen.queryByText("Old result")).toBeNull()
  })
})
