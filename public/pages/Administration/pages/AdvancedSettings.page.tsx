import React from "react"

import { TextArea, Form, Button } from "@fider/components"
import { Failure, actions, Fider, navigator } from "@fider/services"
import { AdminBasePage } from "../components/AdminBasePage"

interface AdvancedSettingsPageProps {
  customCSS: string
  allowedSchemes: string
  searchNoiseWords: string
}

interface AdvancedSettingsPageState {
  customCSS: string
  allowedSchemes: string
  searchNoiseWords: string
  error?: Failure
}

export default class AdvancedSettingsPage extends AdminBasePage<AdvancedSettingsPageProps, AdvancedSettingsPageState> {
  public id = "p-admin-advanced"
  public name = "advanced"
  public title = "Advanced"
  public subtitle = "Manage your site settings"

  constructor(props: AdvancedSettingsPageProps) {
    super(props)

    this.state = {
      customCSS: this.props.customCSS,
      allowedSchemes: this.props.allowedSchemes,
      searchNoiseWords: this.props.searchNoiseWords,
    }
  }

  private setCustomCSS = (customCSS: string): void => {
    this.setState({ customCSS })
  }

  private setAllowedSchemes = (allowedSchemes: string): void => {
    this.setState({ allowedSchemes })
  }

  private setSearchNoiseWords = (searchNoiseWords: string): void => {
    this.setState({ searchNoiseWords })
  }

  private handleSave = async (): Promise<void> => {
    const result = await actions.updateTenantAdvancedSettings(this.state.customCSS, this.state.allowedSchemes, this.state.searchNoiseWords)
    if (result.ok) {
      navigator.reload()
    } else {
      this.setState({ error: result.error })
    }
  }

  public content() {
    return (
      <Form error={this.state.error}>
        <TextArea
          field="customCSS"
          label="Custom CSS"
          disabled={!Fider.session.user.isAdministrator}
          minRows={10}
          value={this.state.customCSS}
          onChange={this.setCustomCSS}
        >
          <p className="text-muted">
            Custom CSS allows you to change the look and feel of Fider and apply your own branding.
            <br />
            This is a powerful and flexible feature, but requires basic understanding of <a href="https://developer.mozilla.org/en-US/docs/Learn/CSS">CSS</a>.
          </p>
          <p className="text-muted">
            Custom CSS might break the design of your site as Fider evolves. You can minimize conflict by following these recommendations:
          </p>
          <ul className="text-muted">
            <li>
              <strong>Avoid nested selectors</strong>: Fider might change the structure of the HTML at any time. It&apos;s likely that such changes would
              invalidate some rules.
            </li>
            <li>
              <strong>Keep it simple</strong>: Customize only the essential.
            </li>
          </ul>
        </TextArea>

        {Fider.settings.allowAllowedSchemes && (
          <TextArea
            field="allowedSchemes"
            label="Allowed URL Schemes"
            disabled={!Fider.session.user.isAdministrator}
            minRows={3}
            value={this.state.allowedSchemes}
            onChange={this.setAllowedSchemes}
          >
            <p className="text-muted">
              By default, uncommon URL schemes are forbidden in links.
              <br />
              If you want to allow linking monero or bitcoin addresses, you should add <code>^monero:[48]</code> or <code>^bitcoin:(1|3|bc1)</code> here.
            </p>
            <p className="text-muted">
              These are regular expressions, one per line, matched against the link address. <code>^javascript</code> is always rejected.
            </p>
          </TextArea>
        )}

        <TextArea
          field="searchNoiseWords"
          label="Filler Words for Similar Posts"
          disabled={!Fider.session.user.isAdministrator}
          minRows={3}
          value={this.state.searchNoiseWords}
          onChange={this.setSearchNoiseWords}
        >
          <p className="text-muted">
            While someone writes a new post, Fider shows similar posts and ignores these words. Add words that many titles on your site contain, in the language
            of your users.
          </p>
          <p className="text-muted">
            Separate the words with commas, spaces or new lines. Leave empty to ignore no words. The normal search still finds these words.
          </p>
        </TextArea>

        {Fider.session.user.isAdministrator && (
          <div className="field">
            <Button variant="primary" onClick={this.handleSave}>
              Save
            </Button>
          </div>
        )}
      </Form>
    )
  }
}
