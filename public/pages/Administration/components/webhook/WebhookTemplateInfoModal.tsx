import "./WebhookTemplateInfoModal.scss"

import { Button, Loader, Modal } from "@fider/components"
import { WebhookProperties } from "@fider/pages/Administration/components/webhook/WebhookProperties"
import React, { useEffect, useState } from "react"
import { WebhookType } from "@fider/models"
import { actions, StringObject } from "@fider/services"
import { HStack, VStack } from "@fider/components/layout"
import { HoverInfo } from "@fider/components/common/HoverInfo"

interface WebhookTemplateInfoProps {
  type: WebhookType
  isModalOpen: boolean
  onModalClose: () => void
}

interface FunctionSpecification {
  params: {
    type: string
    desc: string
    info?: string
    link?: string
  }[]
  description: string
  info?: string
  link?: string
}

const functions: StringObject<FunctionSpecification> = {
  stripHtml: {
    params: [{ type: "string", desc: "The input string containing HTML to strip" }],
    description: "Strip HTML tags from the input data",
    info: "It removes all tags to keep only content",
  },
  md5: {
    params: [{ type: "string", desc: "The input string to hash" }],
    description: "Hash text using md5 algorithm",
    info: "What is MD5?",
    link: "https://en.wikipedia.org/wiki/MD5",
  },
  lower: {
    params: [{ type: "string", desc: "The input string to lowercase" }],
    description: "Lowercase text",
  },
  upper: {
    params: [{ type: "string", desc: "The input string to uppercase" }],
    description: "Uppercase text",
  },
  markdown: {
    params: [{ type: "string", desc: "The input string containing Markdown to parse" }],
    description: "Convert Markdown to HTML-escaped plain text",
    info: "For example, Tom & Jerry becomes Tom &amp; Jerry. Use it for receivers that display HTML",
  },
  plaintext: {
    params: [{ type: "string", desc: "The input string containing Markdown to convert" }],
    description: "Convert Markdown to plain text, as typed",
    info: "Nothing is escaped, and escaped text such as &lt;script&gt; becomes real markup again. Never send it to a receiver that displays HTML: use markdown there. Wrap it in quote for a JSON field, or in slack for a Slack message",
  },
  format: {
    params: [
      {
        type: "string",
        desc: "The date format according to Go specifications",
        info: "See Go time format",
        link: "https://yourbasic.org/golang/format-parse-string-time-date-example/#standard-time-and-date-formats",
      },
      { type: "time", desc: "The time to format" },
    ],
    description: "Format the given date and time",
  },
  quote: {
    params: [{ type: "string", desc: "The input string to quote" }],
    description: "Enquote a string and escape inner special characters",
    info: "You should use this function when using a value as a JSON field",
  },
  escape: {
    params: [{ type: "string", desc: "The input string to escape" }],
    description: "Escape inner special characters of a string, without enquoting it",
    info: "You should use this function when using a value within an enquoted string",
  },
  slack: {
    params: [{ type: "string", desc: "The input string to escape" }],
    description: "Escape &, < and > for a Slack message",
    info: "Use it on every user-supplied value sent to Slack, so that text like <!channel> is not read as a mention or link. Apply it last, right before quote or escape: plaintext after slack undoes the escaping. Don't combine slack with markdown. Truncate before it, as in slack (truncate .post_title 100)",
    link: "https://docs.slack.dev/messaging/formatting-message-text",
  },
  urlquery: {
    params: [{ type: "string", desc: "The input string to encode as URL query value" }],
    description: "Encode a string into a valid URL query element",
    info: "You should use this function when using a value in URL",
  },
  truncate: {
    params: [
      { type: "string", desc: "The input string to truncate" },
      { type: "number", desc: "Length of output string" },
    ],
    description: "Truncate the string",
  },
}
const textExample = 'A new post entitled "{{ .post_title }}" has been created by {{ .author_name }}.'
const jsonExample = `{
  "title": "New post: {{ escape .post_title }}",
  "content": {{ quote (plaintext .post_description) }},
  "user": {{ quote .author_name }},
  "date": {{ format "2006-01-02T15:04:05-0700" .post_created_at | quote }}
}`
const slackExample = `{
  "text": "New post: <{{ escape .post_url }}|{{ escape (slack .post_title) }}>\\n{{ escape (slack (plaintext .post_description)) }}"
}`
const discordExample = `{
  "content": {{ quote (printf "New post: %s\\n%s" .post_title (truncate (plaintext .post_description) 1800)) }},
  "allowed_mentions": { "parse": [] }
}`

export const WebhookTemplateInfoModal = (props: WebhookTemplateInfoProps) => {
  const [properties, setProperties] = useState<StringObject | null>()

  useEffect(() => {
    let mounted = true
    setProperties(undefined)
    actions.getWebhookHelp(props.type).then((result) => mounted && setProperties(result.ok ? result.data : null))
    return () => {
      mounted = false
    }
  }, [props.type])

  return (
    <Modal.Window className="c-webhook-templateinfo" isOpen={props.isModalOpen} onClose={props.onModalClose} size="large">
      <Modal.Header>Webhook template formatting help</Modal.Header>
      <Modal.Content>
        <VStack spacing={4} divide>
          <div>
            <h3 className="text-title mb-1">What is a template?</h3>
            <p>
              The template engine used is the native Go <code>text/template</code> package. The simpliest way to create a template is to write your text, and
              insert the property name, prefixed by a dot, enclosed in double braces with spaces within (wierd? complete!). Example:
            </p>
            <pre className="text-left">{textExample}</pre>
            <p>
              When using a structured text format such as JSON, you may need to wrap those properties into quotes. But be careful: you must escape values by
              yourself by calling the appropriate function depending of your situation. Example:
            </p>
            <pre className="text-left">{jsonExample}</pre>
            <p>
              Some receivers also give a meaning to characters within the text. Slack reads <code>&lt;...&gt;</code> as a mention or a link, so escape the
              values from users with <code>slack</code>, applied last:
            </p>
            <pre className="text-left">{slackExample}</pre>
            <p>
              Discord pings on <code>@everyone</code>, <code>@here</code> and user or role mentions, so turn mentions off with <code>allowed_mentions</code>. It
              also rejects a <code>content</code> longer than 2000 characters, which can disable the webhook, so truncate the description:
            </p>
            <pre className="text-left">{discordExample}</pre>
            <p>
              <code>plaintext</code> sends the text as typed and must not go to a receiver that displays HTML. Use <code>markdown</code> there.
            </p>
            <Button href="https://pkg.go.dev/text/template" target="_blank" variant="primary">
              Official Go templates documentation
            </Button>
          </div>
          {properties === undefined ? (
            <p className="text-muted">Failed to load help data</p>
          ) : properties === null ? (
            <Loader text="Loading help data" />
          ) : (
            <>
              <div>
                <h3 className="text-title mb-1">Properties</h3>
                <WebhookProperties properties={properties} propsName="Property name" valueName="Example value" />
              </div>
              <div>
                <h3 className="text-title mb-1">Functions</h3>
                <VStack spacing={2} divide>
                  <HStack className="c-webhook-templateinfo__header flex-wrap" spacing={0}>
                    <div className="c-webhook-templateinfo__header-func">Function</div>
                    <div className="c-webhook-templateinfo__header-desc">Description</div>
                    <VStack className="c-webhook-templateinfo__params">
                      <div className="c-webhook-templateinfo__header-params">Parameters</div>
                      <HStack>
                        <div className="c-webhook-templateinfo__header-param">Type</div>
                        <div className="c-webhook-templateinfo__header-param-desc">Description</div>
                      </HStack>
                    </VStack>
                  </HStack>
                  {Object.entries(functions).map(([func, spec]) => (
                    <HStack key={func} className="flex-wrap" spacing={0}>
                      <div className="c-webhook-templateinfo__func">{func}</div>
                      <div className="c-webhook-templateinfo__desc">
                        {spec.description}
                        {spec.info && <HoverInfo text={spec.info} href={spec.link} target="_blank" />}
                      </div>
                      <VStack className="c-webhook-templateinfo__params" spacing={2} divide>
                        {spec.params.map((param, j) => (
                          <HStack key={j} className="flex-wrap" spacing={0}>
                            <div className="c-webhook-templateinfo__param">{param.type}</div>
                            <div className="c-webhook-templateinfo__param-desc">
                              {param.desc}
                              {param.info && <HoverInfo text={param.info} href={param.link} target="_blank" />}
                            </div>
                          </HStack>
                        ))}
                      </VStack>
                    </HStack>
                  ))}
                </VStack>
              </div>
            </>
          )}
        </VStack>
      </Modal.Content>
      <Modal.Footer>
        <Button variant="tertiary" onClick={props.onModalClose}>
          Close
        </Button>
      </Modal.Footer>
    </Modal.Window>
  )
}
