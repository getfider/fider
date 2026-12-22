import React, { useState, useEffect, useRef } from "react"
import { Post, Tag, CurrentUser } from "@fider/models"
import { ListPosts } from "./ListPosts"
import { actions } from "@fider/services"

import { i18n } from "@lingui/core"

import "./SimilarPosts.scss"

interface SimilarPostsProps {
  title: string
  tags: Tag[]
  user?: CurrentUser
}

export const SimilarPosts: React.FC<SimilarPostsProps> = (props) => {
  const [posts, setPosts] = useState<Post[]>([])
  const [isVisible, setIsVisible] = useState(false)
  const isFirstTitle = useRef(true)

  useEffect(() => {
    const delay = isFirstTitle.current ? 0 : 1000
    isFirstTitle.current = false

    if (props.title.length < 2) {
      setIsVisible(false)
      return
    }

    let isLatest = true
    const timer = window.setTimeout(() => {
      actions.findSimilarPosts(props.title).then((response) => {
        if (response.ok && isLatest) {
          setIsVisible(response.data.length > 0)
          setPosts(response.data)
        }
      })
    }, delay)

    return () => {
      isLatest = false
      window.clearTimeout(timer)
    }
  }, [props.title])

  const title_text = i18n._({ id: "home.similar.title", message: "We have similar posts, is your idea already on the list?" })

  const animationClass = isVisible ? "similar-posts-visible" : "similar-posts-hidden"

  return (
    <>
      <div className={`similar-posts-container overflow-auto ${animationClass}`} {...(!isVisible && { inert: "true" })}>
        <div className="mb-4 text-gray-700">{title_text}</div>
        <div className="mb-6">
          <ListPosts posts={posts} tags={props.tags} emptyText="" minimalView={true} />
        </div>
      </div>
    </>
  )
}
