import React, { useEffect } from "react"
import { Header } from "@fider/components"
import { useFider } from "@fider/hooks"
import { notify } from "@fider/services"
import { i18n } from "@lingui/core"

interface AppShellProps {
  page: string
  children: React.ReactNode
}

// Pages that render without the site header
const noHeader = /^(SignIn|SignUp|Legal|OAuthEcho)\//

// Persistent frame around the current page: survives client-side navigation
export const AppShell = (props: AppShellProps) => {
  const fider = useFider()
  const showHeader = !!fider.session.tenant && !noHeader.test(props.page)

  useEffect(() => {
    const params = new URLSearchParams(window.location.search)
    const oauthError = params.get("oauth_error")
    if (!oauthError) return

    const description = params.get("oauth_error_description")
    const message = i18n._({ id: "oauth.signin.error", message: "OAuth sign-in failed. Please try again." })
    notify.error(description ? `${message} (${oauthError}: ${description})` : `${message} (${oauthError})`)

    params.delete("oauth_error")
    params.delete("oauth_error_description")
    const query = params.toString()
    const nextURL = `${window.location.pathname}${query ? `?${query}` : ""}${window.location.hash}`
    window.history.replaceState(null, "", nextURL)
  }, [])

  return (
    <>
      {showHeader && <Header />}
      {props.children}
    </>
  )
}
