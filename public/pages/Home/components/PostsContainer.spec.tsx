import React from "react"
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react"
import { Post, PostStatus, Tag, UserRole, UserStatus } from "@fider/models"
import { http, FiderContext, navigator } from "@fider/services"
import { fiderMock } from "@fider/services/testing"
import { PostsContainer } from "./PostsContainer"

const tag: Tag = { id: 1, name: "Bug", slug: "bug", color: "ff0000", isPublic: true }
const post: Post = {
  id: 1,
  number: 10,
  slug: "add-typescript",
  title: "Add TypeScript",
  description: "",
  createdAt: "",
  status: PostStatus.Open.value,
  user: {
    id: 5,
    name: "John",
    isTrusted: false,
    role: UserRole.Collaborator,
    status: UserStatus.Active,
    avatarURL: "/static/avatars/letter/5/John",
  },
  hasVoted: false,
  response: null,
  votesCount: 5,
  commentsCount: 0,
  tags: [tag.slug],
  isApproved: true,
}

describe("<PostsContainer />", () => {
  const originalURL = window.location.href

  beforeEach(() => {
    jest.useFakeTimers()
    jest.spyOn(http, "get").mockResolvedValue({ ok: true, data: [post] })
    jest.spyOn(navigator, "replaceState").mockImplementation((path) => window.history.replaceState({}, "", path))
  })

  afterEach(() => {
    cleanup()
    jest.clearAllTimers()
    jest.useRealTimers()
    jest.restoreAllMocks()
    window.history.replaceState({}, "", originalURL)
  })

  const renderPosts = () =>
    render(
      <FiderContext.Provider value={fiderMock.notAuthenticated()}>
        <PostsContainer posts={[post]} tags={[tag]} countPerStatus={{ planned: 1 }} />
      </FiderContext.Provider>
    )

  test("adds the tag while preserving current filters and clearing untagged", async () => {
    window.history.replaceState({}, "", "/?query=export&statuses=planned&view=recent&notags=true")
    renderPosts()

    fireEvent.click(screen.getByTitle(tag.name))
    await act(async () => {
      jest.advanceTimersByTime(500)
    })

    expect(http.get).toHaveBeenCalledTimes(1)
    expect(http.get).toHaveBeenCalledWith("/api/v1/posts?tags=bug&statuses=planned&query=export&view=recent")
    const params = new URLSearchParams(window.location.search)
    expect(params.get("tags")).toBe("bug")
    expect(params.get("statuses")).toBe("planned")
    expect(params.get("query")).toBe("export")
    expect(params.get("view")).toBe("recent")
    expect(params.has("notags")).toBe(false)
  })

  test("does not search or change the URL when the tag is already selected", async () => {
    window.history.replaceState({}, "", "/?tags=bug")
    renderPosts()
    const originalTagURL = window.location.href

    fireEvent.click(screen.getByTitle(tag.name))
    await act(async () => {
      jest.advanceTimersByTime(500)
    })

    expect(http.get).not.toHaveBeenCalled()
    expect(window.location.href).toBe(originalTagURL)
  })

  test("ignores the answer for an old query", async () => {
    const answers: Array<(result: any) => void> = []
    jest.spyOn(http, "get").mockImplementation(() => new Promise<any>((resolve) => answers.push(resolve)))
    renderPosts()

    const search = async (value: string) => {
      fireEvent.change(screen.getByPlaceholderText("Search"), { target: { value } })
      await act(async () => {
        jest.advanceTimersByTime(500)
      })
    }
    await search("dark")
    await search("dark mode")
    expect(answers).toHaveLength(2)

    await act(async () => answers[0]({ ok: true, data: [{ ...post, title: "Old result" }] }))
    expect(screen.queryByText("Old result")).toBeNull()
    await act(async () => answers[1]({ ok: true, data: [{ ...post, title: "New result" }] }))
    expect(screen.queryByText("New result")).not.toBeNull()
  })

  test("stops loading when the search fails", async () => {
    jest.spyOn(http, "get").mockResolvedValue({ ok: false, data: [] })
    const { container } = renderPosts()

    fireEvent.change(screen.getByPlaceholderText("Search"), { target: { value: "dark" } })
    await act(async () => {
      jest.advanceTimersByTime(500)
    })
    await act(async () => {
      jest.advanceTimersByTime(500)
    })
    expect(container.querySelector(".c-loader")).toBeNull()
  })
})
