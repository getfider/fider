import * as markdown from "./markdown"
import { fiderAllowedSchemes } from "@fider/hooks"
fiderAllowedSchemes.get = () => "^monero:[48]\n^bitcoin:(1|3|bc1)"

// Payloads that try to get script, event handlers or script URLs through the markdown renderers,
// alone and wrapped in the formatting the previews keep (bold, italic).
const payloads = [
  "<script>alert(1)</script>",
  "<img src=x onerror=alert(1)>",
  "<svg onload=alert(1)>",
  "<svg><script>alert(1)</script></svg>",
  "<math><mtext><table><mglyph><style><img src=x onerror=alert(1)>",
  "<iframe src=javascript:alert(1)>",
  '<a href="javascript:alert(1)">x</a>',
  "<details open ontoggle=alert(1)>",
  "<body onload=alert(1)>",
  "<style>@import 'javascript:alert(1)'</style>",
  '<noscript><p title="</noscript><img src=x onerror=alert(1)>">',
  "<form><button formaction=javascript:alert(1)>x",
  "<object data=javascript:alert(1)>",
  "<base href=javascript:alert(1)//>",
  "<meta http-equiv=refresh content=0;url=javascript:alert(1)>",
  "<template><img src=x onerror=alert(1)></template>",
  '"><img src=x onerror=alert(1)>',
  "'><svg/onload=alert(1)>",
  "&lt;script&gt;alert(1)&lt;/script&gt;",
  "&#60;img src=x onerror=alert(1)&#62;",
  "scriptalert(1)",
  "[x](javascript:alert(1))",
  "[x](JaVaScRiPt:alert(1))",
  "[x](java\tscript:alert(1))",
  "[x](data:text/html;base64,PHNjcmlwdD5hbGVydCgxKTwvc2NyaXB0Pg==)",
  "[x](vbscript:msgbox(1))",
  '[x]("onmouseover="alert(1))',
  '[x](https://a.b "title" onmouseover=alert(1))',
  "![x](javascript:alert(1))",
  '![x" onerror="alert(1)](https://a.b/i.png)',
  '![](fider-image:../../x" onerror="alert(1))',
  '<https://a.b/"onmouseover="alert(1)>',
  "<javascript:alert(1)>",
  "`<script>alert(1)</script>`",
  "```\n<script>alert(1)</script>\n```",
  "@[<img src=x onerror=alert(1)>]",
  '@[" onmouseover="alert(1)]',
  "**<img src=x onerror=alert(1)>**",
  "*<svg onload=alert(1)>*",
  "**a<scr**ipt>alert(1)</script>",
  "**[x](javascript:alert(1))**",
  "<strong onclick=alert(1)>x</strong>",
  '<em style="background:url(javascript:alert(1))">x</em>',
  "> <img src=x onerror=alert(1)>",
  "- <img src=x onerror=alert(1)>",
  "# <img src=x onerror=alert(1)>",
  "| a |\n|---|\n| <img src=x onerror=alert(1)> |",
]

const allowedTags = new Set([
  "P",
  "STRONG",
  "EM",
  "BR",
  "A",
  "IMG",
  "CODE",
  "PRE",
  "UL",
  "OL",
  "LI",
  "BLOCKQUOTE",
  "H1",
  "H2",
  "H3",
  "H4",
  "H5",
  "H6",
  "HR",
  "DEL",
  "SPAN",
  "TABLE",
  "THEAD",
  "TBODY",
  "TR",
  "TH",
  "TD",
  "INPUT",
])
const allowedAttrs = new Set(["href", "src", "alt", "title", "class", "rel", "target", "data-bkey", "align", "type", "checked", "disabled", "start"])

// Parse the output as a browser would and fail on anything that can run script.
const expectSafe = (html: string, label: string) => {
  const root = document.createElement("div")
  root.innerHTML = html
  root.querySelectorAll("*").forEach((el) => {
    if (!allowedTags.has(el.tagName)) throw new Error(`${label}: unexpected <${el.tagName}> in ${html}`)
    for (const attr of Array.from(el.attributes)) {
      if (!allowedAttrs.has(attr.name)) throw new Error(`${label}: unexpected attribute ${attr.name} in ${html}`)
      const value = attr.value.replace(/[^\x21-\x7e]/g, "").toLowerCase()
      if ((attr.name === "href" || attr.name === "src") && /^(javascript|vbscript|data):/.test(value)) {
        throw new Error(`${label}: script URL in ${html}`)
      }
    }
  })
}

describe("markdown output stays safe for hostile input", () => {
  payloads.forEach((payload) => {
    const inputs = [payload, `Intro text **${payload}** more *text* here`, `**${payload}`, `${payload}**`]
    inputs.forEach((input) => {
      test(JSON.stringify(input), () => {
        expectSafe(markdown.full(input), "full")
        const plain = markdown.plainText(input)
        expectSafe(plain, "plainText")
        // Every truncation point, including ones inside tags and entities of the rendered HTML
        for (let n = 0; n <= plain.length + 1; n++) {
          expectSafe(markdown.truncateHTML(plain, n), `truncateHTML(${n})`)
        }
      })
    })
  })
})

test("the safety check rejects unsafe HTML", () => {
  expect(() => expectSafe("<img src=x onerror=alert(1)>", "raw")).toThrow()
  expect(() => expectSafe("<script>alert(1)</script>", "raw")).toThrow()
  expect(() => expectSafe('<a href=" javascript:alert(1)">x</a>', "raw")).toThrow()
  expect(() => expectSafe("<strong>fine</strong>", "raw")).not.toThrow()
})
