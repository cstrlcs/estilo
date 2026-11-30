package estilo_test

import (
	"fmt"
	"strings"

	"github.com/cstrlcs/estilo"
	"github.com/cstrlcs/estilo/css"
)

func styleWindow(host, open string) estilo.Span {
	return estilo.Span{
		Start: strings.Index(host, open) + len(open),
		End:   strings.Index(host, "</style>"),
	}
}

func Example() {
	sheet := estilo.Parse(`@media screen {
  .card { color: red; &:hover { color: blue !important } }
}`, css.Dialect())

	for node := range sheet.All() {
		fmt.Printf("%s %s %q\n", node.Kind, sheet.Text(node.Name), sheet.PreludeText(node))
	}

	fmt.Println(len(sheet.Errors), "errors")
	// Output:
	// at-rule @media "screen"
	// rule  ".card"
	// declaration color "red"
	// rule  "&:hover"
	// declaration color "blue"
	// 0 errors
}

func ExampleSheet_Calls() {
	host := `<template><p class="title">Hi</p></template>
<style>
.title { color: v-bind(color); width: calc(1px + v-bind('size.width')); }
</style>`
	sheet := estilo.ParseWithin(host, styleWindow(host, "<style>"), css.Dialect())

	for node := range sheet.All() {
		if node.Kind != estilo.DeclarationNode {
			continue
		}

		for call := range sheet.Calls(node.Prelude) {
			if sheet.Text(call.Name) != "v-bind" {
				continue
			}

			fmt.Printf(
				"%s at byte %d of the host\n",
				sheet.Text(call.Arguments),
				call.Arguments.Start,
			)
		}
	}
	// Output:
	// color at byte 76 of the host
	// size.width at byte 110 of the host
}

func ExampleSheet_Classes() {
	host := `<template><p :class="$style.title">Hi</p></template>
<style module>
.title { color: red }
:global(.dark) .title.\31 st { color: white }
</style>`
	sheet := estilo.ParseWithin(host, styleWindow(host, "<style module>"), css.Dialect())

	for name := range sheet.Classes("global") {
		fmt.Printf("%s at byte %d of the host\n", estilo.Unescape(sheet.Text(name)), name.Start)
	}
	// Output:
	// title at byte 69 of the host
	// title at byte 106 of the host
	// 1st at byte 112 of the host
}

func ExampleSheet_Normalized() {
	sheet := estilo.Parse(`:root {
  --font: "Inter",  /* default */ sans-serif;
  font-family: "Inter",  /* default */
    sans-serif;
}`, css.Dialect())

	for node := range sheet.All() {
		if node.Kind != estilo.DeclarationNode {
			continue
		}

		fmt.Printf("%s: %s\n", sheet.Text(node.Name), sheet.Normalized(node.Span))
		fmt.Printf("%s value: %s\n", sheet.Text(node.Name), sheet.PreludeText(node))
	}
	// Output:
	// --font: --font: "Inter", sans-serif;
	// --font value: "Inter",  /* default */ sans-serif
	// font-family: font-family: "Inter", sans-serif;
	// font-family value: "Inter", sans-serif
}
