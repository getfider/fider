import React from "react"
import { fireEvent, render, waitFor } from "@testing-library/react"
import { setupModalRoot } from "@fider/services/testing"
import { Fider } from "@fider/services"
import { MultiImageUploader } from "./MultiImageUploader"

beforeEach(() => {
  setupModalRoot()
  Fider.initialize({
    settings: { environment: "development", oauth: [] },
    tenant: { allowedSchemes: "" },
  })
})

describe("<MultiImageUploader />", () => {
  test("adds a new upload slot after uploading until maxUploads is reached", async () => {
    const onChange = jest.fn()
    const { container } = render(<MultiImageUploader field="attachments" maxUploads={2} onChange={onChange} />)

    expect(container.querySelectorAll(".c-image-upload").length).toBe(1)

    // Upload first image -> second empty slot should appear
    const firstInput = container.querySelectorAll('input[type="file"]')[0] as HTMLInputElement
    fireEvent.change(firstInput, { target: { files: [new File(["img1"], "first.png", { type: "image/png" })] } })

    await waitFor(() => {
      expect(container.querySelectorAll(".c-image-upload").length).toBe(2)
    })
    expect(onChange).toHaveBeenLastCalledWith([
      {
        bkey: undefined,
        remove: false,
        upload: { fileName: "first.png", content: btoa("img1"), contentType: "image/png" },
      },
    ])

    // Upload second image -> maxUploads (2) reached, no third slot added
    const secondInput = container.querySelectorAll('input[type="file"]')[1] as HTMLInputElement
    fireEvent.change(secondInput, { target: { files: [new File(["img2"], "second.png", { type: "image/png" })] } })

    await waitFor(() => {
      expect(onChange).toHaveBeenCalledTimes(2)
    })
    expect(container.querySelectorAll(".c-image-upload").length).toBe(2)
  })

  test("renders existing bkeys and emits removed entry when deleted", () => {
    const onChange = jest.fn()
    const { container } = render(
      <MultiImageUploader field="attachments" maxUploads={2} bkeys={["attachments/a.png", "attachments/b.png"]} onChange={onChange} />
    )

    // At maxUploads (2), should render the 2 existing images with no extra empty slot
    expect(container.querySelectorAll(".c-image-upload").length).toBe(2)

    const removeBtn = container.querySelector(".preview button")
    expect(removeBtn).not.toBeNull()
    if (removeBtn) {
      fireEvent.click(removeBtn)
    }

    // One removed -> remaining image + 1 new empty upload slot = 2 uploaders
    expect(container.querySelectorAll(".c-image-upload").length).toBe(2)
    expect(onChange).toHaveBeenCalledWith([{ bkey: "attachments/a.png", remove: true, upload: undefined }])
  })
})
