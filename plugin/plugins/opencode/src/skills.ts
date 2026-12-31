import { existsSync, readdirSync, readFileSync } from "node:fs"
import path from "node:path"

type Meta = Record<string, string | string[]>

// Reads the subset of YAML the skill files under plugins/archcore/ use:
// scalars, one folded `>` scalar, and `- item` lists.
export function frontmatter(text: string): { meta: Meta; body: string } {
  const match = /^---\n([\s\S]*?)\n---\n/.exec(text)
  if (!match) return { meta: {}, body: text }
  const meta: Meta = {}
  let key = ""
  for (const line of match[1].split("\n")) {
    const pair = /^([\w-]+):\s*(.*)$/.exec(line)
    if (pair) {
      key = pair[1]
      meta[key] = pair[2] === "" ? [] : pair[2] === ">" ? "" : pair[2]
      continue
    }
    const current = meta[key]
    const item = /^\s+-\s+(.+)$/.exec(line)
    if (item && Array.isArray(current)) current.push(item[1])
    else if (typeof current === "string" && line.trim()) meta[key] = `${current} ${line.trim()}`.trim()
  }
  return { meta, body: text.slice(match[0].length).replace(/^\n+/, "") }
}

// scalar reads a frontmatter value as text; a double-quoted value is unquoted.
export function scalar(value: string | string[] | undefined): string | undefined {
  if (typeof value !== "string") return undefined
  if (!/^".*"$/.test(value)) return value
  try {
    return JSON.parse(value) as string
  } catch {
    return value
  }
}

export type SkillV2 = { id: string; name: string; description?: string; path: string; content: string }

// bundledSkills reads skills/<dir>/SKILL.md the way OpenCode 2.x parses a skill
// (packages/core/src/config/plugin/skill-file.ts), except that the id is the
// archcore- name, so it never replaces a user skill named plan or review.
export function bundledSkills(dir: string): SkillV2[] {
  return readdirSync(dir, { withFileTypes: true })
    .filter((entry) => entry.isDirectory() && existsSync(path.join(dir, entry.name, "SKILL.md")))
    .map((entry) => entry.name)
    .sort()
    .map((name) => {
      const file = path.join(dir, name, "SKILL.md")
      const { meta, body } = frontmatter(readFileSync(file, "utf8"))
      const id = scalar(meta.name) ?? name
      const description = scalar(meta.description)
      return { id, name: id, ...(description ? { description } : {}), path: file, content: body }
    })
}
