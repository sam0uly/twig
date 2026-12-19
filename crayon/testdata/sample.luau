-- Luau typed module
--[[ block comment ]]
export type Player = {
    name: string,
    score: number,
    active: boolean,
}

local function greet(p: Player): string
    if not p.active then
        return "inactive"
    end
    return `Hello {p.name}, score={p.score}!`
end
