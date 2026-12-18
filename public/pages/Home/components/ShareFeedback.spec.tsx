import React from "react"
import { screen, fireEvent, render, waitFor } from "@testing-library/react"
import { setupModalRoot } from "@fider/services/testing"
import { Fider, FiderContext, http } from "@fider/services"
import { ShareFeedback } from "./ShareFeedback"

const signedIn = Fider.initialize({
  settings: { environment: "development", oauth: [] },
  tenant: { allowedSchemes: "" },
  user: { name: "Jon Snow" },
})

beforeEach(() => {
  setupModalRoot()
  window.localStorage.clear()
})

const renderWithTitle = (title: string, fider = signedIn) => {
  render(
    <FiderContext.Provider value={fider}>
      <ShareFeedback isOpen={true} placeholder="" onClose={() => undefined} tags={[]} />
    </FiderContext.Provider>
  )
  fireEvent.change(screen.getByRole("textbox", { name: /title/i }), { target: { value: title } })
}

// Translations are mocked out in tests, so query by structure rather than text.
const submitButton = () => document.querySelector(".c-share-feedback-signin button")
const hint = () => document.querySelector(".c-share-feedback__title-hint")

// The server counts UTF-8 bytes (minimum 10), so 4 CJK characters (12 bytes) are enough.
describe("<ShareFeedback /> submit button", () => {
  test.each([["abcdefghij"], ["深色模式"], ["ダークモード"]])("is enabled for %s", (title) => {
    renderWithTitle(title)
    expect(submitButton()).toBeEnabled()
    expect(hint()).toBeNull()
  })

  test.each([[""], ["abcdefghi"], ["農民曆"], ["  abc   def  "]])("is disabled with a hint for %p", (title) => {
    renderWithTitle(title)
    expect(submitButton()).toBeDisabled()
    expect(hint()).not.toBeNull()
  })
})

describe("<ShareFeedback /> signed out", () => {
  const signedOut = () => Fider.initialize({ settings: { environment: "development", oauth: [] }, tenant: { allowedSchemes: "", isEmailAuthAllowed: true } })
  const signIn = () => document.querySelector(".c-share-feedback-signin")

  test("sign-in is locked while the title is too short", () => {
    renderWithTitle("深色", signedOut())
    expect(signIn()).toHaveAttribute("inert")
    expect(hint()).not.toBeNull()
  })

  test("sign-in unlocks once the title is long enough", () => {
    renderWithTitle("深色模式", signedOut())
    expect(signIn()).not.toHaveAttribute("inert")
    expect(hint()).toBeNull()
  })
})

describe("<ShareFeedback /> private & anonymous toggles", () => {
  test("passes isPrivate and isAnonymous flags to createPost API", async () => {
    const authed = Fider.initialize({
      settings: { environment: "development", oauth: [] },
      tenant: { allowedSchemes: "" },
      user: { name: "Jon Snow" },
    })
    const spy = jest.spyOn(http, "post").mockResolvedValue({
      ok: true,
      data: { id: 1, number: 1, title: "Confidential concern", slug: "confidential-concern-a1b2c3", isApproved: true, isPrivate: true, isAnonymous: true },
    })

    renderWithTitle("Confidential concern", authed)
    const checkboxes = screen.getAllByRole("checkbox")
    expect(checkboxes.length).toBe(2)

    fireEvent.click(checkboxes[0]) // Private post
    fireEvent.click(checkboxes[1]) // Post anonymously
    const btn = submitButton()
    expect(btn).not.toBeNull()
    if (btn) {
      fireEvent.click(btn)
    }

    await waitFor(() => {
      expect(spy).toHaveBeenCalledWith("/api/v1/posts", {
        title: "Confidential concern",
        description: "",
        attachments: [],
        tags: [],
        isPrivate: true,
        isAnonymous: true,
      })
    })
    spy.mockRestore()
  })

  test("signed-out guest can submit privately without signing in", async () => {
    const signedOut = Fider.initialize({
      settings: { environment: "development", oauth: [] },
      tenant: { allowedSchemes: "", isEmailAuthAllowed: true },
    })
    const spy = jest.spyOn(http, "post").mockResolvedValue({
      ok: true,
      data: { id: 2, number: 2, title: "Guest private report", slug: "guest-private-report-xyz123", isApproved: true, isPrivate: true, isAnonymous: true },
    })

    renderWithTitle("Guest private report", signedOut)
    const checkboxes = screen.getAllByRole("checkbox")
    fireEvent.click(checkboxes[0]) // Private post (anonymous is already checked & locked for guests)

    const guestSubmit = document.querySelector(".c-share-feedback-guest-submit")
    expect(guestSubmit).not.toBeNull()
    expect(guestSubmit).toBeEnabled()
    if (guestSubmit) {
      fireEvent.click(guestSubmit)
    }

    await waitFor(() => {
      expect(spy).toHaveBeenCalledWith("/api/v1/posts", {
        title: "Guest private report",
        description: "",
        attachments: [],
        tags: [],
        isPrivate: true,
        isAnonymous: true,
      })
    })
    spy.mockRestore()
  })
})
