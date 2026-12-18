import "./ShareFeedback.scss"

import React, { useEffect, useRef, useState } from "react"
import { SignInControl } from "@fider/components/common/SignInControl"
import { Modal, CloseIcon, Form, Button, Input, LegalFooter } from "@fider/components/common"
import { useFider } from "@fider/hooks"
import { Trans } from "@lingui/react/macro"
import { actions, Failure, querystring, classSet, cache, navigator } from "@fider/services"
import { toText } from "@fider/services/markdown"
import { i18n } from "@lingui/core"
import { Tag } from "@fider/models"
import { SimilarPosts } from "../components/SimilarPosts"
import { TagsSelect } from "@fider/components/common/TagsSelect"
import CommentEditor from "@fider/components/common/form/CommentEditor"
import {
  CACHE_KEYS,
  clearCache,
  clearCachedDescription,
  getCachedDescription,
  getCachedIsAnonymous,
  getCachedIsPrivate,
  getCachedTags,
  getCachedTitle,
  setCachedDescription,
  setCachedIsAnonymous,
  setCachedIsPrivate,
  setCachedTags,
  setCachedTitle,
  setPostPending,
} from "./PostCache"
import { useAttachments } from "@fider/hooks/useAttachments"

interface ShareFeedbackProps {
  isOpen: boolean
  placeholder: string
  onClose: () => void
  tags: Tag[]
}

export const ShareFeedback: React.FC<ShareFeedbackProps> = (props) => {
  const fider = useFider()
  const { isOpen, onClose } = props

  const getTagsCachedValue = (): Tag[] => {
    if (!canEditTags) {
      return []
    }

    const cacheValue = getCachedTags()
    const urlValue = querystring.get("tags")
    const combined = [...cacheValue, ...urlValue.split(",")]
    const tagsAsStrings = Array.from(new Set(combined.map((s) => s.trim()).filter((s) => s.length > 0)))

    return props.tags.filter((tag) => tagsAsStrings.includes(tag.slug))
  }

  const getTitleManuallyEditedValue = (): boolean => {
    // If the cached title deviates from the description, it means the user manually edited it
    return getCachedTitle() !== getCachedDescription()
  }

  const canEditTags = fider.settings.postWithTags && props.tags.length > 0

  const descriptionTemplate = fider.session.tenant.descriptionTemplate || ""
  const hasCachedDraft = getCachedDescription().trim() !== ""
  const prefillTemplate = !hasCachedDraft && descriptionTemplate !== ""

  const [title, setTitle] = useState(getCachedTitle())
  const [description, setDescription] = useState(prefillTemplate ? descriptionTemplate : getCachedDescription())
  const { attachments, handleImageUploaded, getImageSrc, clearAttachments } = useAttachments({
    cacheKey: CACHE_KEYS.ATTACHMENT,
    useLocalStorage: true,
    maxAttachments: 3,
  })
  const [tags, setTags] = useState(getTagsCachedValue())
  const [isPrivate, setIsPrivate] = useState(getCachedIsPrivate())
  const [isAnonymous, setIsAnonymous] = useState(getCachedIsAnonymous())
  const [submittedPrivateNumber, setSubmittedPrivateNumber] = useState<number | undefined>(undefined)
  const [error, setError] = useState<Failure | undefined>(undefined)
  const [justVerified, setJustVerified] = useState(false)
  const titleRef = useRef<HTMLInputElement>()
  const editorRef = useRef<HTMLDivElement>(null)
  const [titleManuallyEdited, setTitleManuallyEdited] = useState(prefillTemplate ? true : getTitleManuallyEditedValue())
  const [isInitialMount, setIsInitialMount] = useState(true)

  useEffect(() => {
    setIsInitialMount(false)
  }, [])

  // Handle browser back button
  useEffect(() => {
    if (isOpen) {
      // Push a new state when modal opens
      window.history.pushState({ modalOpen: true }, "", window.location.href)

      const handlePopState = () => {
        // If we're going back and the modal is open, close it
        if (isOpen) {
          onClose()
        }
      }

      window.addEventListener("popstate", handlePopState)

      return () => {
        window.removeEventListener("popstate", handlePopState)
      }
    }
  }, [isOpen, onClose])

  // Handle modal close - go back in history if we pushed a state
  const handleClose = () => {
    // Check if we can go back (and if the previous state was pushed by us)
    if (window.history.state?.modalOpen) {
      window.history.back()
    } else {
      onClose()
    }
  }

  useEffect(() => {
    if (!titleManuallyEdited && !isInitialMount && !description.startsWith("![](fider-image:attachments")) {
      // Find newline in the original markdown content for truncation
      let newlineIndex = Math.min(description.indexOf("\n"), 80)
      if (newlineIndex == -1) {
        newlineIndex = 80
      }

      // Get the truncated markdown content and convert to plain text
      const truncatedMarkdown = description.substring(0, newlineIndex)
      const autoTitle = toText(truncatedMarkdown)

      handleTitleChange(autoTitle, false)
    }
  }, [description, titleManuallyEdited])

  useEffect(() => {
    if (isOpen && editorRef.current) {
      // Small delay to ensure modal is fully rendered
      setTimeout(() => {
        // Focus the editor
        const editorContent = editorRef.current?.querySelector(".ProseMirror")
        if (editorContent) {
          ;(editorContent as HTMLElement).focus()
        }
      }, 100)
    }
  }, [isOpen])

  // Handlers for post input changes
  const handleTitleChange = (value: string, isManualEdit = true) => {
    setTitle(value)
    setCachedTitle(value)
    // If this is a manual edit (not auto-generated from description),
    // mark the title as manually edited so we stop auto-populating.
    // Once the user has touched the title we keep it manually edited even
    // if they clear it, otherwise clearing would re-trigger auto-population
    // from the description.
    if (isManualEdit) {
      setTitleManuallyEdited(true)
    }
  }

  const handleKeyDown = (e: KeyboardEvent) => {
    if (e.key === "Enter") {
      e.preventDefault()
    }
  }

  const handleTagsChanged = (newTags: Tag[]) => {
    setCachedTags(newTags.map((tag) => tag.slug))
    setTags(newTags)
  }

  const handleDescriptionChange = (value: string) => {
    // If the description is emptied (e.g. the prefilled template is deleted),
    // remove it from the cache so reopening the modal prefills the template again
    // instead of restoring an empty draft.
    if (value.trim() === "") {
      clearCachedDescription()
    } else {
      setCachedDescription(value)
    }
    setDescription(value)
  }

  const onSubmitFeedback = () => {
    setPostPending(true)
  }

  const clearError = () => setError(undefined)

  const finaliseFeedback = async (asGuest = false) => {
    if (title) {
      const minDelay = new Promise((resolve) => setTimeout(resolve, 1000))
      const submitAnonymous = asGuest || !isAuthenticated || isAnonymous

      const [result] = await Promise.all([
        actions.createPost(
          title,
          description,
          attachments,
          tags.map((tag) => tag.slug),
          { isPrivate, isAnonymous: submitAnonymous }
        ),
        minDelay,
      ])

      if (result.ok) {
        clearError()
        clearCache()
        clearAttachments()
        setTitle("")
        setDescription("")
        setIsPrivate(false)
        setIsAnonymous(false)
        if (asGuest && result.data.isPrivate) {
          setSubmittedPrivateNumber(result.data.number)
          return
        }
        if (!result.data.isApproved) {
          cache.session.set("POST_CREATED_MODERATION", "true")
          if (asGuest) {
            setSubmittedPrivateNumber(result.data.number)
            return
          }
        } else {
          cache.session.set("POST_CREATED_SUCCESS", "true")
        }
        navigator.goTo(`/posts/${result.data.number}/${result.data.slug}`)
      } else if (result.error) {
        setError(result.error)
      }
    }
  }

  const onCodeVerified = (): void => {
    // The user is signed in from here on, even if createPost fails (e.g. title too short).
    // Switch to the authenticated view so the consumed code can't be resubmitted (#1672).
    setJustVerified(true)
    finaliseFeedback()
  }

  const handleEditorFocus = () => {
    // This function is called when the editor is focused
    // We don't need to do anything special here
  }

  const isAuthenticated = fider.session.isAuthenticated || justVerified
  // The server checks the title length in UTF-8 bytes (Go's len), so count the same way,
  // otherwise CJK titles the server accepts can't be submitted (#1738).
  const isTitleLongEnough = new TextEncoder().encode(title.replace(/\s+/g, " ").trim()).length >= 10

  return (
    <Modal.Window className="c-share-feedback" isOpen={isOpen} onClose={handleClose} size="fullscreen" center={false}>
      <Modal.Header>
        <div className="flex flex-items-center justify-end">
          <CloseIcon closeModal={handleClose} />
        </div>
      </Modal.Header>
      <Modal.Content>
        <div className="c-share-feedback__content mb-4">
          <h1 className="text-large pb-6">
            <Trans id="newpost.modal.title">Share your idea...</Trans>
          </h1>
          <div className="c-share-feedback-form">
            <Form error={error}>
              <div ref={editorRef} className="mb-4">
                <CommentEditor
                  field="description"
                  onChange={handleDescriptionChange}
                  onFocus={handleEditorFocus}
                  initialValue={description}
                  disabled={fider.isReadOnly}
                  maxAttachments={3}
                  maxImageSizeKB={5 * 1024}
                  placeholder={i18n._({
                    id: "newpost.modal.description.placeholder",
                    message: "Tell us about it. Explain it fully, don't hold back, the more information the better.",
                  })}
                  onImageUploaded={handleImageUploaded}
                  onGetImageSrc={getImageSrc}
                />
              </div>
              <SimilarPosts title={title} tags={props.tags} />
              <Input
                field="title"
                inputRef={titleRef}
                maxLength={255}
                label={i18n._({ id: "newpost.modal.title.label", message: "Give your idea a title" })}
                value={title}
                disabled={fider.isReadOnly}
                onChange={handleTitleChange}
                onKeyDown={handleKeyDown}
                placeholder={i18n._({ id: "newpost.modal.title.placeholder", message: "Something short and snappy, sum it up in a few words" })}
              >
                {!isTitleLongEnough && (
                  <p className="c-share-feedback__title-hint text-sm text-blue-600 mt-1 pl-1">
                    <Trans id="newpost.modal.title.tooshort">Keep going - add a few more words!</Trans>
                  </p>
                )}
              </Input>
              {canEditTags && (
                <div className="c-form-field">
                  <label>
                    <Trans id="label.tags">Tags</Trans>
                  </label>
                  <div className={classSet({ "c-form-field": true })}>
                    <TagsSelect tags={props.tags} selectionChanged={handleTagsChanged} selected={tags} alwaysEditing={true} canEdit={true} />
                  </div>
                </div>
              )}
              <div className="c-form-field mt-4">
                <div className="flex flex-col gap-2">
                  <label className="flex flex-items-center gap-2 text-sm cursor-pointer">
                    <input
                      type="checkbox"
                      checked={isPrivate}
                      disabled={fider.isReadOnly}
                      onChange={(e) => {
                        const checked = e.target.checked
                        setIsPrivate(checked)
                        setCachedIsPrivate(checked)
                      }}
                    />
                    <span>
                      <strong>
                        <Trans id="newpost.modal.private.label">Private post</Trans>
                      </strong>{" "}
                      <span className="text-muted">
                        <Trans id="newpost.modal.private.hint">— Only visible to you and staff/admins</Trans>
                      </span>
                    </span>
                  </label>
                  <label className="flex flex-items-center gap-2 text-sm cursor-pointer">
                    <input
                      type="checkbox"
                      checked={!isAuthenticated || isAnonymous}
                      disabled={fider.isReadOnly || !isAuthenticated}
                      onChange={(e) => {
                        const checked = e.target.checked
                        setIsAnonymous(checked)
                        setCachedIsAnonymous(checked)
                      }}
                    />
                    <span>
                      <strong>
                        <Trans id="newpost.modal.anonymous.label">Post anonymously</Trans>
                      </strong>{" "}
                      <span className="text-muted">
                        <Trans id="newpost.modal.anonymous.hint">— Your identity is hidden from everyone, including admins</Trans>
                      </span>
                    </span>
                  </label>
                </div>
              </div>
            </Form>
          </div>
        </div>
        {submittedPrivateNumber !== undefined ? (
          <div className="c-share-feedback__content text-center">
            <h2 className="text-title mb-2">
              <Trans id="newpost.modal.guest.submitted.title">Thank you! Your submission has been received.</Trans>
            </h2>
            <p className="text-muted text-sm mb-4">
              <Trans id="newpost.modal.guest.submitted.description">
                Submission #{submittedPrivateNumber} was recorded anonymously with no email or account required. Only staff/admins can view private submissions.
              </Trans>
            </p>
            <Button
              variant="primary"
              onClick={() => {
                setSubmittedPrivateNumber(undefined)
                handleClose()
              }}
            >
              <Trans id="action.done">Done</Trans>
            </Button>
          </div>
        ) : !isAuthenticated ? (
          <>
            <div className="c-share-feedback__content">
              <div className="flex flex-col flex-items-center gap-2">
                <Button
                  className="c-share-feedback-guest-submit"
                  variant="primary"
                  onClick={() => finaliseFeedback(true)}
                  disabled={!isTitleLongEnough || fider.isReadOnly}
                >
                  <Trans id="newpost.modal.submit.anonymous">Submit Anonymously (No Sign-In)</Trans>
                </Button>
                <p className="text-xs text-muted text-center">
                  <Trans id="newpost.modal.submit.anonymous.hint">No email or login required. Your submission is completely anonymous.</Trans>
                </p>
              </div>
            </div>
            <div className="c-share-feedback__content">
              <div
                className={classSet({ "c-share-feedback-signin": true, "c-share-feedback-signin--locked": !isTitleLongEnough })}
                {...(!isTitleLongEnough && { inert: "true" })}
              >
                <h2 className="text-title text-center mb-4">
                  <Trans id="newpost.modal.submit.signin.optional">Or sign in to receive updates</Trans>
                </h2>
                <SignInControl
                  onSubmit={onSubmitFeedback}
                  onCodeVerified={onCodeVerified}
                  signInButtonText={i18n._({ id: "signin.message.email", message: "Continue with Email" })}
                  useEmail={true}
                  redirectTo={fider.settings.baseURL}
                />
              </div>
            </div>
          </>
        ) : (
          <div className="c-share-feedback__content">
            <div className="c-share-feedback-signin">
              <div className="flex justify-center">
                <Button variant="primary" onClick={() => finaliseFeedback(false)} disabled={!isTitleLongEnough}>
                  <Trans id="newpost.modal.submit">Submit your idea</Trans>
                </Button>
              </div>
            </div>
          </div>
        )}
        {!isAuthenticated ? <LegalFooter /> : null}
      </Modal.Content>
    </Modal.Window>
  )
}
