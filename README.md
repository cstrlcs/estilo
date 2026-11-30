# estilo

A strict Go parser for CSS, SCSS and Tailwind CSS with exact byte offsets.

```sh
go get github.com/cstrlcs/estilo
```

```go
sheet := estilo.Parse(".card { color: red; &:hover { color: blue } }", css.Dialect())

for node := range sheet.All() {
	fmt.Println(node.Kind, sheet.Text(node.Name), sheet.PreludeText(node))
}

for _, found := range sheet.Errors {
	fmt.Println(found.Code, sheet.Text(found.Span))
}
```

MIT, see [LICENSE](LICENSE).
