import React from "react"
import { VStack } from "@fider/components/layout"

export const PostsSkeleton = () => (
  <>
    {[1, 2, 3].map((card) => (
      <div key={card} className="c-posts-container__post c-posts-container__skeleton" aria-hidden="true">
        <VStack spacing={4}>
          <div className="bg-gray-400 h-5 w-max-4xl rounded" />
          <div className="bg-gray-400 h-4 w-full rounded" />
          <div className="bg-gray-400 h-4 w-max-6xl rounded" />
          <div className="bg-gray-400 h-5 w-20 rounded" />
        </VStack>
      </div>
    ))}
  </>
)
