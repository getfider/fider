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
    <Message alignment="center" type="success">
      <Trans id="freeplan.limit.notice">
        Nice work, you&apos;ve got 250 posts! It also means you&apos;ve reached the limit of our free plan.{" "}
        <a className="text-link" href="/admin/billing">
          Please head to billing and switch-up to the Pro plan
        </a>
        . Thanks
      </Trans>
    </Message>
  )
}
