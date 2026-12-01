import React from "react"
import { Trans } from "@lingui/react/macro"
import { useFider } from "@fider/hooks"
import { PostStatus } from "@fider/models"
import { Message } from "./common"

const FREE_PLAN_POST_LIMIT = 250

interface FreePlanLimitNoticeProps {
  countPerStatus: { [key: string]: number }
}

// Uses the post counts the home page already loads, so the banner costs no extra query
export const FreePlanLimitNotice = (props: FreePlanLimitNoticeProps) => {
  const fider = useFider()
  if (!fider.settings.isBillingEnabled || fider.session.tenant.isPro || !fider.session.isAuthenticated || !fider.session.user.isAdministrator) {
    return null
  }

  const total = Object.entries(props.countPerStatus).reduce((sum, [status, count]) => (status === PostStatus.Deleted.value ? sum : sum + count), 0)
  if (total < FREE_PLAN_POST_LIMIT) {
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
