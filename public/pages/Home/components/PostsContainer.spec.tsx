import React from "react"
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react"
import { Post, PostStatus, Tag, UserRole, UserStatus } from "@fider/models"
import { actions, FiderContext, navigator } from "@fider/services"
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
    jest.spyOn(actions, "searchPosts").mockImplementation(jest.fn().mockResolvedValue({ ok: true, data: [post] }))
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

    expect(actions.searchPosts).toHaveBeenCalledTimes(1)
    expect(actions.searchPosts).toHaveBeenCalledWith(
      expect.objectContaining({ tags: ["bug"], statuses: ["planned"], query: "export", view: "recent", noTags: false })
    )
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

    expect(actions.searchPosts).not.toHaveBeenCalled()
    expect(window.location.href).toBe(originalTagURL)
  })
})
