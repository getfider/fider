import React from "react"
import { Trans } from "@lingui/react/macro"
import { useFider } from "@fider/hooks"
import { Message } from "./common"

export const FreePlanLimitNotice = () => {
  const fider = useFider()
  if (!fider.session.isAuthenticated || !fider.session.user.isOverFreePlanLimit) {
    return null
  }

  return (
    <Message alignment="center" type="warning">
      <Trans id="freeplan.limit.notice">
        Good work, you&apos;ve reached 250 posts! That does mean you&apos;ve hit the limit of our free plan. Please{" "}
        <a className="text-link" href="/admin/billing">
          head over to billing and switch up to the Pro plan
        </a>
        . Thanks!
      </Trans>
    </Message>
  )
}
