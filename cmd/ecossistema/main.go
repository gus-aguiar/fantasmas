package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"fantasmas/internal/ecossistema"
)

const limiteEntrada = 1 << 20

type dependencias struct {
	agora   func() time.Time
	adapter func(opcoes) ecossistema.Adapter
	servir  func(*http.Server) error
}
type opcoes struct {
	banco, autor, humano, endereco, bot, missao, workspace, dir string
	confirmar, habilitar, demo                                  bool
}
type runner struct{}

func (runner) Run(ctx context.Context, argv ...string) (string, error) {
	if len(argv) == 0 {
		return "", errors.New("comando ausente")
	}
	b, e := exec.CommandContext(ctx, argv[0], argv[1:]...).Output()
	return string(b), e
}
func main() { os.Exit(rodar(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, dependencias{})) }
func lerJSON(in io.Reader, dst any) error {
	b, e := io.ReadAll(io.LimitReader(in, limiteEntrada+1))
	if e != nil {
		return e
	}
	if len(b) > limiteEntrada {
		return errors.New("entrada excede 1 MiB")
	}
	d := json.NewDecoder(strings.NewReader(string(b)))
	d.DisallowUnknownFields()
	if e = d.Decode(dst); e != nil {
		return fmt.Errorf("JSON inválido: %w", e)
	}
	var extra any
	if e = d.Decode(&extra); e != io.EOF {
		return errors.New("entrada deve conter um único objeto JSON")
	}
	return nil
}
func rodar(args []string, in io.Reader, out, er io.Writer, d dependencias) int {
	f := flag.NewFlagSet("ecossistema", flag.ContinueOnError)
	f.SetOutput(er)
	var o opcoes
	f.StringVar(&o.banco, "banco", "", "arquivo SQLite local (pasta privada)")
	f.StringVar(&o.autor, "autor", "", "identidade auditável de quem comanda")
	f.StringVar(&o.humano, "ateste-humano", "", "identidade que declara decisão humana, não login")
	f.BoolVar(&o.confirmar, "confirmar", false, "confirma a mutação explícita")
	f.BoolVar(&o.habilitar, "habilitar-herdr", false, "habilita adapter Herdr neste pedido")
	f.BoolVar(&o.demo, "demo", false, "fixture sintética sem banco")
	f.StringVar(&o.endereco, "endereco", "127.0.0.1:7482", "endereço loopback do painel")
	f.StringVar(&o.bot, "bot", "", "bot para next/perfil-conferir")
	f.StringVar(&o.missao, "missao", "", "filtro de missão para next")
	f.StringVar(&o.workspace, "workspace", "", "ID explícito do workspace Herdr")
	f.StringVar(&o.dir, "dir", "", "diretório explícito de execução")
	f.Usage = func() {
		fmt.Fprintln(er, "Uso: ecossistema [flags] init|comando|projecao|next|perfil-conferir|despachar|reconciliar|servir\nFlags devem vir antes do subcomando. HTTP é somente leitura; nenhum cron ou merge.")
		f.PrintDefaults()
	}
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	falha := func(err error) int { fmt.Fprintln(er, "ecossistema:", err); return 1 }
	if f.NArg() != 1 {
		f.Usage()
		return 2
	}
	cmd := f.Arg(0)
	if d.agora == nil {
		d.agora = time.Now
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	imprimir := func(v any) int {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if e := enc.Encode(v); e != nil {
			return falha(e)
		}
		return 0
	}
	leitura := func(ctx context.Context) (ecossistema.Projecao, error) {
		agora := d.agora().UTC()
		if o.demo {
			return ecossistema.Projetar(ecossistema.Demo(agora), agora), nil
		}
		e, err := ecossistema.Ler(ctx, o.banco)
		if errors.Is(err, ecossistema.ErrAusente) {
			return ecossistema.SemFonte(agora, "banco ainda não inicializado"), nil
		}
		if err != nil {
			return ecossistema.Projecao{}, err
		}
		return ecossistema.Projetar(e, agora), nil
	}
	switch cmd {
	case "projecao":
		if o.banco == "" && !o.demo {
			return falha(errors.New("informe --banco ou --demo"))
		}
		p, e := leitura(ctx)
		if e != nil {
			return falha(e)
		}
		return imprimir(p)
	case "servir":
		if err := ecossistema.ValidarEndereco(o.endereco); err != nil {
			return falha(err)
		}
		if o.banco == "" && !o.demo {
			return falha(errors.New("informe --banco ou --demo"))
		}
		s := &http.Server{Addr: o.endereco, Handler: ecossistema.Handler(leitura), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
		fmt.Fprintln(er, "Painel local somente leitura em http://"+o.endereco)
		servir := d.servir
		if servir == nil {
			servir = func(s *http.Server) error { return s.ListenAndServe() }
		}
		if e := servir(s); e != nil && !errors.Is(e, http.ErrServerClosed) {
			return falha(e)
		}
		return 0
	case "next":
		var e ecossistema.Estado
		var err error
		if o.demo {
			e = ecossistema.Demo(d.agora())
		} else {
			e, err = ecossistema.Ler(ctx, o.banco)
		}
		if err != nil {
			return falha(err)
		}
		escolha, err := ecossistema.Proxima(e, o.bot, o.missao, d.agora())
		if err != nil {
			return falha(err)
		}
		return imprimir(escolha)
	}
	if o.demo {
		return falha(errors.New("demo é somente leitura"))
	}
	if o.banco == "" || o.autor == "" || !o.confirmar {
		return falha(errors.New("mutação exige --banco, --autor e --confirmar"))
	}
	if o.humano != "" && o.humano != o.autor {
		return falha(errors.New("ateste humano deve ser igual ao autor explícito"))
	}
	switch cmd {
	case "init", "comando", "perfil-conferir", "despachar", "reconciliar":
	default:
		return falha(errors.New("subcomando desconhecido"))
	}
	// Somente init pode criar: erro de caminho em outro comando não vira banco novo.
	if cmd != "init" {
		if _, err := ecossistema.Ler(ctx, o.banco); err != nil {
			return falha(err)
		}
	}
	var entrada ecossistema.Comando
	if cmd == "comando" {
		if err := lerJSON(in, &entrada); err != nil {
			return falha(err)
		}
		if entrada.Autor != o.autor {
			return falha(errors.New("autor do envelope difere de --autor"))
		}
		var dados struct {
			Humano       string          `json:"humano"`
			Encerramento json.RawMessage `json:"encerramento"`
		}
		_ = json.Unmarshal(entrada.Dados, &dados)
		humano := map[string]bool{ecossistema.CmdPoliticaDefinir: true, ecossistema.CmdGateDecidir: true, ecossistema.CmdPerfilAprovar: true, ecossistema.CmdCasoEncerrar: true, ecossistema.CmdCasoAgrupar: true}
		// Encerrar um efeito (libera a ação presa) também é decisão de pessoa.
		encerra := entrada.Tipo == ecossistema.CmdEfeitoReconciliar && len(dados.Encerramento) > 0 && string(dados.Encerramento) != "null"
		if (humano[entrada.Tipo] || encerra) && (o.humano == "" || dados.Humano != o.humano) {
			return falha(errors.New("decisão exige --ateste-humano igual ao autor e ao campo humano"))
		}
		// A CLI não registra prova observada por um JSON: esse caminho é o adapter.
		if entrada.Tipo == ecossistema.CmdPerfilAplicar || entrada.Tipo == "perfil.conferir" {
			return falha(errors.New("use perfil-conferir para observar o adapter"))
		}
	}
	l, err := ecossistema.Abrir(o.banco)
	if err != nil {
		return falha(err)
	}
	defer l.Fechar()
	if cmd == "init" {
		e, err := l.Estado(ctx)
		if err != nil {
			return falha(err)
		}
		return imprimir(map[string]any{"revisao": e.Revisao, "politica": e.Politica})
	}
	if cmd == "comando" {
		r, err := l.ExecutarAgora(ctx, entrada, d.agora().UTC())
		if err != nil {
			return falha(err)
		}
		return imprimir(r)
	}
	ad := func() ecossistema.Adapter {
		if d.adapter != nil {
			return d.adapter(o)
		}
		return &ecossistema.AdapterHerdr{Runner: runner{}, Habilitado: o.habilitar, Workspace: o.workspace, Dir: o.dir, Harness: "claude", ComandoVersao: []string{"herdr", "--version"}, Agora: d.agora}
	}
	switch cmd {
	case "perfil-conferir":
		var p ecossistema.PedidoPerfil
		if err := lerJSON(in, &p); err != nil {
			return falha(err)
		}
		if p.Autor != o.autor {
			return falha(errors.New("autor do pedido difere de --autor"))
		}
		p.Agora, p.Relogio = d.agora().UTC(), d.agora
		r, e := ecossistema.AplicarPerfil(ctx, l, ad(), p)
		if e != nil {
			return falha(e)
		}
		return imprimir(r)
	case "despachar":
		var p ecossistema.PedidoDespacho
		if err := lerJSON(in, &p); err != nil {
			return falha(err)
		}
		if p.Autor != o.autor {
			return falha(errors.New("autor do pedido difere de --autor"))
		}
		if !o.habilitar {
			return falha(errors.New("despacho exige --habilitar-herdr além de --confirmar"))
		}
		p.Habilitar, p.Confirmar, p.Agora, p.Relogio = o.habilitar, o.confirmar, d.agora().UTC(), d.agora
		r, e := ecossistema.Despachar(ctx, l, ad(), p)
		if e != nil {
			return falha(e)
		}
		return imprimir(r)
	case "reconciliar":
		var p ecossistema.PedidoReconciliacao
		if err := lerJSON(in, &p); err != nil {
			return falha(err)
		}
		if p.Autor != o.autor {
			return falha(errors.New("autor do pedido difere de --autor"))
		}
		p.Agora, p.Relogio = d.agora().UTC(), d.agora
		r, e := ecossistema.Reconciliar(ctx, l, ad(), p)
		if e != nil {
			return falha(e)
		}
		return imprimir(r)
	}
	return 2
}
