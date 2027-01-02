import React from "react"
import { act, cleanup, render, screen } from "@testing-library/react"
import { Post, PostStatus, UserRole, UserStatus } from "@fider/models"
import { http, FiderContext, Result } from "@fider/services"
import { fiderMock } from "@fider/services/testing"
import { SimilarPosts } from "./SimilarPosts"

const postWithTitle = (title: string): Post => ({
  id: 1,
  number: 1,
  slug: "a-post",
  title,
  description: "",
  createdAt: "",
  status: PostStatus.Open.value,
  user: { id: 5, name: "John", isTrusted: false, role: UserRole.Visitor, status: UserStatus.Active, avatarURL: "" },
  hasVoted: false,
  response: null,
  votesCount: 0,
  commentsCount: 0,
  tags: [],
  isApproved: true,
})

describe("<SimilarPosts />", () => {
  let answers: Array<(result: Result<Post[]>) => void>

  beforeEach(() => {
    jest.useFakeTimers()
    answers = []
    jest.spyOn(http, "get").mockImplementation(() => new Promise<Result<any>>((resolve) => answers.push(resolve)))
  })

  afterEach(() => {
    cleanup()
    jest.useRealTimers()
    jest.restoreAllMocks()
  })

  const page = (title: string) => (
    <FiderContext.Provider value={fiderMock.notAuthenticated()}>
      <SimilarPosts title={title} tags={[]} />
    </FiderContext.Provider>
  )

  const wait = (ms: number) =>
    act(async () => {
      jest.advanceTimersByTime(ms)
    })

  const answer = (index: number, title: string) =>
    act(async () => {
      answers[index]({ ok: true, data: [postWithTitle(title)] })
    })

  test("asks once for the first title", async () => {
    render(page("dark mode"))
    await wait(2000)
    expect(http.get).toHaveBeenCalledTimes(1)
  })

  test("sends the full title", async () => {
    render(page("Add support for dark mode"))
    await wait(1000)
    expect(http.get).toHaveBeenCalledWith("/api/v1/similarposts?query=Add+support+for+dark+mode")
  })

  test("ignores the answer for an old title", async () => {
    const { rerender } = render(page(""))
    rerender(page("dark"))
    await wait(1000)
    rerender(page("calendar"))
    await wait(1000)
    expect(http.get).toHaveBeenCalledTimes(2)

    await answer(1, "New result")
    await answer(0, "Old result")
    expect(screen.queryByText("New result")).not.toBeNull()
    expect(screen.queryByText("Old result")).toBeNull()
  })

  test("stays hidden when the title was cleared before the answer", async () => {
    const { rerender, container } = render(page(""))
    rerender(page("dark"))
    await wait(1000)
    rerender(page(""))
    await wait(1000)

    await answer(0, "Old result")
    expect(container.querySelector(".similar-posts-visible")).toBeNull()
  })
})
