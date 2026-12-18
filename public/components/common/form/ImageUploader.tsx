import "./ImageUploader.scss"

import React, { useContext, useRef, useState } from "react"
import { ValidationContext } from "./Form"
import { DisplayError, hasError } from "./DisplayError"
import { classSet, fileToBase64, uploadedImageURL } from "@fider/services"
import { Button, Icon, Modal } from "@fider/components"
import { ImageUpload } from "@fider/models"
import IconPhotograph from "@fider/assets/images/heroicons-photograph.svg"
import { i18n } from "@lingui/core"

const hardFileSizeLimit = 5 * 1024 * 1024

interface ImageUploaderProps {
  children?: React.ReactNode
  instanceID?: string
  field: string
  label?: string
  bkey?: string
  disabled?: boolean
  addImageButton?: React.ReactNode
  onChange(state: ImageUpload, instanceID?: string, previewURL?: string): void
}

export const ImageUploader: React.FC<ImageUploaderProps> = (props) => {
  const ctx = useContext(ValidationContext)
  const fileSelector = useRef<HTMLInputElement | null>(null)

  const [upload, setUpload] = useState<ImageUpload["upload"]>(undefined)
  const [remove, setRemove] = useState(false)
  const [previewURL, setPreviewURL] = useState<string | undefined>(() => uploadedImageURL(props.bkey))
  const [showModal, setShowModal] = useState(false)

  const fileChanged = async (e: React.ChangeEvent<HTMLInputElement>) => {
    // Clear error for this field when user interacts with it
    if (ctx.clearError && hasError(props.field, ctx.error)) {
      ctx.clearError(props.field)
    }

    if (e.target.files && e.target.files[0]) {
      const file = e.target.files[0]
      if (file.size > hardFileSizeLimit) {
        alert(
          i18n._({
            id: "validation.custom.maximagesize",
            values: { megabytes: hardFileSizeLimit / 1024 / 1024 },
            message: "The image size must be smaller than {megabytes}MB.",
          })
        )
        return
      }

      const base64 = await fileToBase64(file)
      const nextUpload = {
        fileName: file.name,
        content: base64,
        contentType: file.type,
      }
      const nextPreviewURL = `data:${file.type};base64,${base64}`

      setUpload(nextUpload)
      setRemove(false)
      setPreviewURL(nextPreviewURL)

      props.onChange(
        {
          bkey: props.bkey,
          upload: nextUpload,
          remove: false,
        },
        props.instanceID,
        nextPreviewURL
      )
    }
  }

  const removeFile = () => {
    // Clear error for this field when user interacts with it
    if (ctx.clearError && hasError(props.field, ctx.error)) {
      ctx.clearError(props.field)
    }

    if (fileSelector.current) {
      fileSelector.current.value = ""
    }

    setUpload(undefined)
    setRemove(true)
    setPreviewURL(undefined)

    props.onChange(
      {
        bkey: props.bkey,
        remove: true,
        upload: undefined,
      },
      props.instanceID,
      undefined
    )
  }

  const selectFile = () => {
    fileSelector.current?.click()
  }

  const openModal = () => {
    setShowModal(true)
  }

  const closeModal = () => {
    setShowModal(false)
  }

  const isUploading = !!upload
  const hasFile = (!remove && !!props.bkey) || isUploading

  return (
    <div
      className={classSet({
        "c-form-field": true,
        "c-image-upload": true,
        "m-error": hasError(props.field, ctx.error),
      })}
    >
      <Modal.Window className="c-image-viewer-modal" isOpen={showModal} onClose={closeModal} center={false} size="fluid">
        <Modal.Content>
          <img alt="" src={previewURL} />
        </Modal.Content>

        <Modal.Footer>
          <Button variant="tertiary" onClick={closeModal}>
            Close
          </Button>
        </Modal.Footer>
      </Modal.Window>

      {props.label && <label htmlFor={`input-${props.field}`}>{props.label}</label>}

      {hasFile && (
        <div className="preview h-20">
          <img alt="" onClick={openModal} src={previewURL} />
          {!props.disabled && (
            <Button onClick={removeFile} variant="danger">
              X
            </Button>
          )}
        </div>
      )}

      <input ref={fileSelector} type="file" onChange={fileChanged} accept="image/*" />
      {!hasFile &&
        (props.addImageButton ? (
          <div onClick={selectFile}>{props.addImageButton}</div>
        ) : (
          <Button onClick={selectFile} disabled={props.disabled}>
            <Icon sprite={IconPhotograph} />
          </Button>
        ))}
      <DisplayError fields={[props.field]} error={ctx.error} />
      {props.children}
    </div>
  )
}
