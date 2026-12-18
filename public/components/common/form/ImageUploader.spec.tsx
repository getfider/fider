import React from "react"
import { act, fireEvent, render, waitFor } from "@testing-library/react"
import { setupModalRoot } from "@fider/services/testing"
import { Fider } from "@fider/services"
import { ValidationContext } from "./Form"
import { ImageUploader } from "./ImageUploader"

beforeEach(() => {
  setupModalRoot()
  Fider.initialize({
    settings: { environment: "development", oauth: [] },
    tenant: { allowedSchemes: "" },
  })
})

describe("<ImageUploader />", () => {
  test("renders upload button when no file is present and opens file input on click", async () => {
    const onChange = jest.fn()
    const { container } = render(<ImageUploader field="logo" label="Logo" onChange={onChange} />)

    expect(container.querySelector("label")?.textContent).toBe("Logo")
    expect(container.querySelector(".preview")).toBeNull()

    const fileInput = container.querySelector('input[type="file"]') as HTMLInputElement
    const clickSpy = jest.spyOn(fileInput, "click")
    const uploadButton = container.querySelector("button")
    expect(uploadButton).not.toBeNull()
    if (uploadButton) {
      await act(async () => {
        fireEvent.click(uploadButton)
      })
    }
    expect(clickSpy).toHaveBeenCalledTimes(1)
  })

  test("renders existing image from bkey and allows removing it", async () => {
    const onChange = jest.fn()
    const { container } = render(<ImageUploader field="logo" bkey="logos/abc.png" instanceID="inst-1" onChange={onChange} />)

    const previewImg = container.querySelector(".preview img") as HTMLImageElement
    expect(previewImg).not.toBeNull()
    expect(previewImg.src).toContain("/static/images/logos/abc.png")

    const removeButton = container.querySelector(".preview button")
    expect(removeButton).not.toBeNull()
    if (removeButton) {
      await act(async () => {
        fireEvent.click(removeButton)
      })
    }

    expect(container.querySelector(".preview")).toBeNull()
    expect(onChange).toHaveBeenCalledWith({ bkey: "logos/abc.png", remove: true, upload: undefined }, "inst-1", undefined)
  })

  test("hides remove button when disabled", () => {
    const onChange = jest.fn()
    const { container } = render(<ImageUploader field="logo" bkey="logos/abc.png" disabled={true} onChange={onChange} />)

    expect(container.querySelector(".preview img")).not.toBeNull()
    expect(container.querySelector(".preview button")).toBeNull()
  })

  test("reads selected file, displays preview, clears validation error, and calls onChange", async () => {
    const onChange = jest.fn()
    const clearError = jest.fn()
    const { container } = render(
      <ValidationContext.Provider value={{ error: { errors: [{ field: "logo", message: "Invalid image" }] }, clearError }}>
        <ImageUploader field="logo" instanceID="inst-2" onChange={onChange} />
      </ValidationContext.Provider>
    )

    const fileInput = container.querySelector('input[type="file"]') as HTMLInputElement
    const file = new File(["hello"], "avatar.png", { type: "image/png" })
    fireEvent.change(fileInput, { target: { files: [file] } })

    await waitFor(() => {
      expect(onChange).toHaveBeenCalledWith(
        {
          bkey: undefined,
          remove: false,
          upload: {
            fileName: "avatar.png",
            content: btoa("hello"),
            contentType: "image/png",
          },
        },
        "inst-2",
        `data:image/png;base64,${btoa("hello")}`
      )
    })

    expect(clearError).toHaveBeenCalledWith("logo")
    expect(container.querySelector(".preview img")).not.toBeNull()
  })

  test("alerts and ignores files larger than 5MB", () => {
    const onChange = jest.fn()
    const alertSpy = jest.spyOn(window, "alert").mockImplementation(() => undefined)
    const { container } = render(<ImageUploader field="logo" onChange={onChange} />)

    const fileInput = container.querySelector('input[type="file"]') as HTMLInputElement
    const hugeFile = new File(["x"], "huge.png", { type: "image/png" })
    Object.defineProperty(hugeFile, "size", { value: 6 * 1024 * 1024 })
    fireEvent.change(fileInput, { target: { files: [hugeFile] } })

    expect(alertSpy).toHaveBeenCalledTimes(1)
    expect(onChange).not.toHaveBeenCalled()
    alertSpy.mockRestore()
  })
})
