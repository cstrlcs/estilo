package scss

import "github.com/cstrlcs/estilo/internal/core"

const useOrder = core.Leading

func atRules(cssFunctionResult []string) func(name string) core.AtRule {
	return func(name string) core.AtRule {
		return atRule(name, cssFunctionResult)
	}
}

func atRule(name string, cssFunctionResult []string) core.AtRule {
	switch unescaped := core.Unescape(name); unescaped {
	case "use", "forward":
		return core.AtRule{
			Block:        core.Forbidden,
			Placement:    core.TopLevel,
			Order:        useOrder,
			PlainStrings: true,
		}
	case "charset":
		return core.AtRule{PlainStrings: true}
	case "import", "return", "debug", "warn", "error", "extend":
		return core.AtRule{
			Block:        core.Forbidden,
			Order:        core.Ordinary,
			PlainStrings: unescaped == "import",
		}
	case "content":
		return core.AtRule{Block: core.Forbidden, InDeclarations: true, Order: core.Ordinary}
	case "include":
		return core.AtRule{InDeclarations: true, Order: core.Ordinary}
	case "mixin", "at-root":
		return core.AtRule{Block: core.Required, Order: core.Ordinary}
	case "if", "else", "each", "for", "while", "media", "supports", "-moz-document":
		return core.AtRule{Block: core.Required, Contents: core.Inherited, Order: core.Ordinary}
	default:
		if core.NamesInclude([]string{"function"}, name) {
			return core.AtRule{Order: core.Ordinary, RawDeclarations: cssFunctionResult}
		}

		return core.AtRule{Order: core.Ordinary}
	}
}
