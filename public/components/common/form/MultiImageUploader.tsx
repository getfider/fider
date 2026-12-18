import React, { useContext, useRef, useState } from "react"
import { ImageUploader } from "./ImageUploader"
import { ImageUpload } from "@fider/models"
import { ValidationContext, hasError, DisplayError } from "@fider/components"
import { classSet } from "@fider/services"

import "./MultiImageUploader.scss"

interface MultiImageUploaderProps {
  field: string
  maxUploads: number
  bkeys?: string[]
  addImageButton?: React.ReactNode
  onChange?: (uploads: ImageUpload[]) => void
  noPadding?: boolean
}

interface UploaderInstance {
  id: string
  bkey?: string
  upload?: ImageUpload
}

const hasEmptyUploadSlot = (instances: UploaderInstance[]): boolean => {
  return instances.some((instance) => !instance.bkey && instance.upload == null)
}

export const MultiImageUploader: React.FC<MultiImageUploaderProps> = (props) => {
  const ctx = useContext(ValidationContext)
  const nextId = useRef(0)

  const createInstance = (bkey?: string): UploaderInstance => {
    nextId.current += 1
    return {
      id: `image-uploader-${nextId.current}`,
      bkey,
    }
  }

  const [instances, setInstances] = useState<UploaderInstance[]>(() => {
    const initial: UploaderInstance[] = []
    if (props.bkeys) {
      for (const bkey of props.bkeys) {
        initial.push(createInstance(bkey))
      }
    }

    if (initial.length < props.maxUploads) {
      initial.push(createInstance())
    }

    return initial
  })

  const [removed, setRemoved] = useState<ImageUpload[]>([])

  const imageUploaded = (upload: ImageUpload, instanceID: string) => {
    // Clear error for this field when user interacts with it
    if (ctx.clearError && hasError(props.field, ctx.error)) {
      ctx.clearError(props.field)
    }

    let nextInstances: UploaderInstance[]
    let nextRemoved = removed

    if (upload.remove) {
      if (upload.bkey) {
        nextRemoved = [...removed, upload]
      }
      nextInstances = instances.filter((instance) => instance.id !== instanceID)
    } else {
      nextInstances = instances.map((instance) => (instance.id === instanceID ? { ...instance, upload } : instance))
    }

    if (nextInstances.length < props.maxUploads && !hasEmptyUploadSlot(nextInstances)) {
      nextInstances = [...nextInstances, createInstance()]
    }

    setInstances(nextInstances)
    setRemoved(nextRemoved)

    if (props.onChange) {
      const uploads = nextInstances
        .map((instance) => instance.upload)
        .concat(nextRemoved)
        .filter((x): x is ImageUpload => !!x)
      props.onChange(uploads)
    }
  }

  return (
    <div
      className={classSet({
        "c-form-field": true,
        "c-multi-image-uploader": true,
        "m-error": hasError(props.field, ctx.error),
        "pt-0": props.noPadding,
      })}
    >
      <div className="c-multi-image-uploader-instances">
        {instances.map((instance) => (
          <ImageUploader
            key={instance.id}
            bkey={instance.bkey}
            instanceID={instance.id}
            field="attachment"
            onChange={(upload, instanceID) => imageUploaded(upload, instanceID || "")}
            addImageButton={props.addImageButton}
          />
        ))}
      </div>
      <DisplayError fields={[props.field]} error={ctx.error} />
    </div>
  )
}
