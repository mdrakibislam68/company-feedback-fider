import React from "react"
import { screen, fireEvent, render, waitFor } from "@testing-library/react"
import { Fider, FiderContext, http } from "@fider/services"
import { Comment, Post, UserRole, UserStatus } from "@fider/models"
import { CommentInput } from "./CommentInput"
import { ShowComment } from "./ShowComment"

const mockPost: Post = {
  id: 1,
  number: 1,
  slug: "test-post",
  title: "Test Post",
  description: "Test description",
  createdAt: "2026-01-01T00:00:00Z",
  status: "open",
  user: { id: 0, name: "Anonymous", role: UserRole.Visitor, status: UserStatus.Active, avatarURL: "/static/avatars/letter/0/Anonymous", isTrusted: false },
  hasVoted: false,
  response: null,
  votesCount: 0,
  commentsCount: 1,
  tags: [],
  isApproved: true,
  isPrivate: true,
  isAnonymous: true,
  isMine: true,
}

const initStaff = () =>
  Fider.initialize({
    settings: { environment: "development", oauth: [] },
    tenant: { allowedSchemes: "" },
    user: { id: 1, name: "Jon Snow", role: UserRole.Administrator, isAdministrator: true, isCollaborator: true },
  })

const initVisitor = () =>
  Fider.initialize({
    settings: { environment: "development", oauth: [] },
    tenant: { allowedSchemes: "" },
    user: { id: 2, name: "Arya Stark", role: UserRole.Visitor, isAdministrator: false, isCollaborator: false },
  })

beforeEach(() => {
  window.sessionStorage.clear()
  jest.restoreAllMocks()
})

describe("<CommentInput /> internal note & anonymous controls", () => {
  test("staff sees internal note checkbox and toggling it sends isInternal: true and hides anonymous option", async () => {
    const staffSession = initStaff()
    const spy = jest.spyOn(http, "post").mockResolvedValue({ ok: true, data: { id: 10 } })
    window.sessionStorage.setItem("CommentInput-Comment-Title-1", "Staff triage note")

    const { container } = render(
      <FiderContext.Provider value={staffSession}>
        <CommentInput post={mockPost} onCommentAdded={() => undefined} />
      </FiderContext.Provider>
    )

    const checkboxes = screen.getAllByRole("checkbox")
    expect(checkboxes.length).toBe(2) // internal note + anonymous

    // Check internal note -> anonymous checkbox disappears
    fireEvent.click(checkboxes[0])
    expect(screen.getAllByRole("checkbox").length).toBe(1)

    const submitBtn = container.querySelector(".c-button--primary")
    expect(submitBtn).not.toBeNull()
    if (submitBtn) {
      fireEvent.click(submitBtn)
    }
    await waitFor(() => {
      expect(spy).toHaveBeenCalledWith("/api/v1/posts/1/comments", {
        content: "Staff triage note",
        attachments: [],
        parentId: undefined,
        isInternal: true,
        isAnonymous: false,
      })
    })
  })

  test("regular visitor only sees anonymous checkbox and sends isAnonymous: true", async () => {
    const visitorSession = initVisitor()
    const spy = jest.spyOn(http, "post").mockResolvedValue({ ok: true, data: { id: 11 } })
    window.sessionStorage.setItem("CommentInput-Comment-Title-1", "Anonymous reply")

    const { container } = render(
      <FiderContext.Provider value={visitorSession}>
        <CommentInput post={mockPost} onCommentAdded={() => undefined} />
      </FiderContext.Provider>
    )

    const checkboxes = screen.getAllByRole("checkbox")
    expect(checkboxes.length).toBe(1) // only anonymous, no internal note

    fireEvent.click(checkboxes[0])
    const submitBtn = container.querySelector(".c-button--primary")
    expect(submitBtn).not.toBeNull()
    if (submitBtn) {
      fireEvent.click(submitBtn)
    }
    await waitFor(() => {
      expect(spy).toHaveBeenCalledWith("/api/v1/posts/1/comments", {
        content: "Anonymous reply",
        attachments: [],
        parentId: undefined,
        isInternal: false,
        isAnonymous: true,
      })
    })
  })

  test("signed-out guest can post an anonymous comment without signing in", async () => {
    const guestSession = Fider.initialize({
      settings: { environment: "development", oauth: [] },
      tenant: { allowedSchemes: "" },
    })
    const spy = jest.spyOn(http, "post").mockResolvedValue({ ok: true, data: { id: 12 } })
    window.sessionStorage.setItem("CommentInput-Comment-Title-1", "Guest comment without email")

    const { container } = render(
      <FiderContext.Provider value={guestSession}>
        <CommentInput post={mockPost} onCommentAdded={() => undefined} />
      </FiderContext.Provider>
    )

    const submitBtn = container.querySelector(".c-button--primary")
    expect(submitBtn).not.toBeNull()
    expect(submitBtn).toBeEnabled()
    if (submitBtn) {
      fireEvent.click(submitBtn)
    }
    await waitFor(() => {
      expect(spy).toHaveBeenCalledWith("/api/v1/posts/1/comments", {
        content: "Guest comment without email",
        attachments: [],
        parentId: undefined,
        isInternal: false,
        isAnonymous: true,
      })
    })
  })
})

describe("<ShowComment /> internal note styling & anonymous ownership", () => {
  test("renders internal note card modifier for internal comments", () => {
    const staffSession = initStaff()
    const internalComment: Comment = {
      id: 5,
      content: "Internal discussion",
      createdAt: "2026-01-01T00:00:00Z",
      user: { id: 1, name: "Jon Snow", role: UserRole.Administrator, status: UserStatus.Active, avatarURL: "/avatar", isTrusted: true },
      isApproved: true,
      isInternal: true,
    }

    const { container } = render(
      <FiderContext.Provider value={staffSession}>
        <ShowComment post={mockPost} comment={internalComment} onChanged={() => undefined} />
      </FiderContext.Provider>
    )

    expect(container.querySelector(".c-comment__card--internal")).not.toBeNull()
  })

  test("allows anonymous comment author to see edit/delete options via isMine even when user.id is 0", () => {
    const visitorSession = initVisitor()
    const anonComment: Comment = {
      id: 6,
      content: "My anonymous comment",
      createdAt: "2026-01-01T00:00:00Z",
      user: { id: 0, name: "Anonymous", role: UserRole.Visitor, status: UserStatus.Active, avatarURL: "/static/avatars/letter/0/Anonymous", isTrusted: false },
      isApproved: true,
      isAnonymous: true,
      isMine: true,
    }

    const { container } = render(
      <FiderContext.Provider value={visitorSession}>
        <ShowComment post={mockPost} comment={anonComment} onChanged={() => undefined} />
      </FiderContext.Provider>
    )

    expect(container.textContent).toContain("Anonymous")
    expect(container.querySelector(".c-comment__card--internal")).toBeNull()
  })
})
