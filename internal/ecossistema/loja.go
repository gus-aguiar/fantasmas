package ecossistema

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"modernc.org/sqlite"
)

// versaoSchema é o schema que este binário sabe ler e escrever, guardado no
// user_version do arquivo. A versão 2 acrescenta ao snapshot os efeitos, as
// entregas, o fence e o relógio; a 3, os tickets, casos, entregas de negócio,
// propostas de perfil, rotinas e alertas; a 4, a política global. Não há migração automática: arquivo de outra
// versão é recusado com ErrSchema, sem ser alterado, tanto ao ler quanto ao abrir.
const versaoSchema = 4

// Espera pela trava de escrita: o SQLite aguarda esperaTravaMs por tentativa e
// a loja tenta tentativasTrava vezes antes de devolver ErrOcupado.
const (
	esperaTravaMs   = 5000
	tentativasTrava = 3
)

// schema cria o snapshot (linha única), os eventos append-only e os recibos.
const schema = `
CREATE TABLE snapshot (
	id      INTEGER PRIMARY KEY CHECK (id = 1),
	revisao INTEGER NOT NULL,
	estado  TEXT    NOT NULL
);
CREATE TABLE eventos (
	seq     INTEGER PRIMARY KEY AUTOINCREMENT,
	revisao INTEGER NOT NULL UNIQUE,
	comando TEXT    NOT NULL UNIQUE,
	autor   TEXT    NOT NULL,
	tipo    TEXT    NOT NULL,
	dados   TEXT    NOT NULL,
	em      TEXT    NOT NULL
);
CREATE TRIGGER eventos_sem_update BEFORE UPDATE ON eventos
BEGIN SELECT RAISE(ABORT, 'eventos é append-only'); END;
CREATE TRIGGER eventos_sem_delete BEFORE DELETE ON eventos
BEGIN SELECT RAISE(ABORT, 'eventos é append-only'); END;
CREATE TABLE recibos (
	comando          TEXT    PRIMARY KEY,
	autor            TEXT    NOT NULL,
	tipo             TEXT    NOT NULL,
	revisao_esperada INTEGER NOT NULL,
	dados            TEXT    NOT NULL,
	revisao          INTEGER NOT NULL,
	resultado        TEXT    NOT NULL
);
`

// Loja é o banco aberto para escrita. O snapshot no arquivo é a fonte única:
// a loja não guarda estado em memória entre chamadas.
type Loja struct {
	db *sql.DB
}

// consulta é o que *sql.DB e *sql.Tx têm em comum para ler.
type consulta interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Abrir cria explicitamente (diretório 0700, arquivo 0600, schema) e abre o
// banco para escrita. Recusa diretório ou arquivo já existente com permissão
// para grupo ou outros, e arquivo com schema que não conhece.
func Abrir(caminho string) (*Loja, error) {
	return abrir(caminho, esperaTravaMs)
}

// abrir é o Abrir com a espera pela trava (em ms, por tentativa) escolhida por
// quem chama; os testes de trava presa usam uma espera curta.
func abrir(caminho string, esperaMs int) (*Loja, error) {
	caminho, err := filepath.Abs(caminho)
	if err != nil {
		return nil, fmt.Errorf("ecossistema: caminho do banco: %w", err)
	}
	dir := filepath.Dir(caminho)
	info, err := os.Stat(dir)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("ecossistema: criar diretório do banco: %w", err)
		}
	case err != nil:
		return nil, fmt.Errorf("ecossistema: diretório do banco: %w", err)
	case !info.IsDir():
		return nil, fmt.Errorf("ecossistema: %s não é diretório", dir)
	case info.Mode().Perm()&0o077 != 0:
		return nil, fmt.Errorf("%w: diretório %s está %04o, precisa ser 0700", ErrPermissao, dir, info.Mode().Perm())
	}

	arq, err := os.OpenFile(caminho, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	switch {
	case err == nil:
		arq.Close()
	case errors.Is(err, os.ErrExist):
		if err := conferirArquivo(caminho); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("ecossistema: criar banco: %w", err)
	}

	db, err := sql.Open("sqlite", dsn(caminho, false, esperaMs))
	if err != nil {
		return nil, fmt.Errorf("ecossistema: abrir banco: %w", err)
	}
	db.SetMaxOpenConns(1)
	l := &Loja{db: db}
	if err := l.preparar(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	return l, nil
}

// Ler devolve o estado abrindo o banco somente para leitura. Não cria
// diretório nem arquivo: sem banco, devolve ErrAusente.
func Ler(ctx context.Context, caminho string) (Estado, error) {
	caminho, err := filepath.Abs(caminho)
	if err != nil {
		return Estado{}, fmt.Errorf("ecossistema: caminho do banco: %w", err)
	}
	if _, err := os.Stat(caminho); errors.Is(err, os.ErrNotExist) {
		return Estado{}, fmt.Errorf("%w: %s", ErrAusente, caminho)
	} else if err != nil {
		return Estado{}, fmt.Errorf("ecossistema: banco: %w", err)
	}
	if err := conferirArquivo(caminho); err != nil {
		return Estado{}, err
	}
	db, err := sql.Open("sqlite", dsn(caminho, true, esperaTravaMs))
	if err != nil {
		return Estado{}, fmt.Errorf("ecossistema: abrir banco: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	// Uma transação de leitura para a versão e o snapshot virem do mesmo instante.
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Estado{}, erroDeBanco("ler banco", err)
	}
	defer tx.Rollback()
	versao, err := versaoDe(ctx, tx)
	if err != nil {
		return Estado{}, err
	}
	if versao != versaoSchema {
		return Estado{}, erroDeVersao(caminho, versao)
	}
	return carregar(ctx, tx)
}

// Fechar libera o banco. Pode ser chamado mais de uma vez.
func (l *Loja) Fechar() error {
	return l.db.Close()
}

// Estado devolve o snapshot atual, validado.
func (l *Loja) Estado(ctx context.Context) (Estado, error) {
	return carregar(ctx, l.db)
}

// Executar aplica um comando numa transação de escrita exclusiva entre
// processos: confere o recibo (replay idêntico devolve o mesmo recibo, antes de
// olhar a revisão), compara a revisão global, valida e grava snapshot, evento e
// recibo juntos. Qualquer erro desfaz tudo.
func (l *Loja) Executar(ctx context.Context, c Comando) (Recibo, error) {
	dados, err := conferirComando(c)
	if err != nil {
		return Recibo{}, err
	}
	tx, err := l.iniciarEscrita(ctx)
	if err != nil {
		return Recibo{}, err
	}
	defer tx.Rollback()

	var antigo struct {
		autor, tipo, dados, resultado string
		esperada, revisao             int64
	}
	err = tx.QueryRowContext(ctx,
		`SELECT autor, tipo, revisao_esperada, dados, revisao, resultado FROM recibos WHERE comando = ?`, c.ID).
		Scan(&antigo.autor, &antigo.tipo, &antigo.esperada, &antigo.dados, &antigo.revisao, &antigo.resultado)
	switch {
	case err == nil:
		if antigo.autor != c.Autor || antigo.tipo != c.Tipo || antigo.esperada != c.Revisao || antigo.dados != dados {
			return Recibo{}, fmt.Errorf("%w: comando %s", ErrConflito, c.ID)
		}
		return Recibo{Revisao: antigo.revisao, Resultado: json.RawMessage(antigo.resultado)}, nil
	case !errors.Is(err, sql.ErrNoRows):
		return Recibo{}, erroDeBanco("ler recibo", err)
	}

	e, err := carregar(ctx, tx)
	if err != nil {
		return Recibo{}, err
	}
	if c.Revisao != e.Revisao {
		return Recibo{}, fmt.Errorf("%w: global está em %d, comando %s esperava %d", ErrRevisao, e.Revisao, c.ID, c.Revisao)
	}
	aplicado, err := comHoraDoHost(c)
	if err != nil {
		return Recibo{}, err
	}
	resultado, err := aplicar(&e, aplicado)
	if err != nil {
		return Recibo{}, err
	}
	novo, err := json.Marshal(e)
	if err != nil {
		return Recibo{}, fmt.Errorf("ecossistema: codificar snapshot: %w", err)
	}

	res, err := tx.ExecContext(ctx, `UPDATE snapshot SET revisao = ?, estado = ? WHERE id = 1 AND revisao = ?`,
		e.Revisao, string(novo), c.Revisao)
	if err != nil {
		return Recibo{}, erroDeBanco("gravar snapshot", err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return Recibo{}, fmt.Errorf("%w: snapshot mudou durante o comando %s", ErrRevisao, c.ID)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO eventos (revisao, comando, autor, tipo, dados, em) VALUES (?, ?, ?, ?, ?, ?)`,
		e.Revisao, c.ID, c.Autor, c.Tipo, string(aplicado.Dados), time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		return Recibo{}, erroDeBanco("gravar evento", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO recibos (comando, autor, tipo, revisao_esperada, dados, revisao, resultado) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.Autor, c.Tipo, c.Revisao, dados, e.Revisao, string(resultado)); err != nil {
		return Recibo{}, erroDeBanco("gravar recibo", err)
	}
	if err := tx.Commit(); err != nil {
		return Recibo{}, erroDeBanco("confirmar comando", err)
	}
	return Recibo{Revisao: e.Revisao, Resultado: resultado}, nil
}

// iniciarEscrita abre a transação com BEGIN IMMEDIATE (pelo _txlock do DSN),
// insistindo um número limitado de vezes quando outro processo segura a trava.
func (l *Loja) iniciarEscrita(ctx context.Context) (*sql.Tx, error) {
	var err error
	for i := 0; i < tentativasTrava; i++ {
		var tx *sql.Tx
		if tx, err = l.db.BeginTx(ctx, nil); err == nil {
			return tx, nil
		}
		if !ocupado(err) {
			break
		}
	}
	return nil, erroDeBanco("iniciar escrita", err)
}

// preparar cria o schema num arquivo recém-criado e recusa o que não conhece.
func (l *Loja) preparar(ctx context.Context) error {
	tx, err := l.iniciarEscrita(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	versao, err := versaoDe(ctx, tx)
	if err != nil {
		return err
	}
	switch versao {
	case versaoSchema:
		_, err := carregar(ctx, tx)
		return err
	case 0:
		var objetos int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master`).Scan(&objetos); err != nil {
			return erroDeBanco("conferir banco novo", err)
		}
		if objetos != 0 {
			return fmt.Errorf("%w: o arquivo já tem tabelas de outra origem", ErrSchema)
		}
	default:
		return erroDeVersao("", versao)
	}
	vazio, err := json.Marshal(estadoVazio())
	if err != nil {
		return fmt.Errorf("ecossistema: codificar snapshot: %w", err)
	}
	if _, err := tx.ExecContext(ctx, schema); err != nil {
		return erroDeBanco("criar schema", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO snapshot (id, revisao, estado) VALUES (1, 0, ?)`, string(vazio)); err != nil {
		return erroDeBanco("criar snapshot", err)
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, versaoSchema)); err != nil {
		return erroDeBanco("gravar versão do schema", err)
	}
	if err := tx.Commit(); err != nil {
		return erroDeBanco("confirmar schema", err)
	}
	return nil
}

// carregar lê, decodifica e valida o snapshot.
func carregar(ctx context.Context, q consulta) (Estado, error) {
	var revisao int64
	var bruto string
	if err := q.QueryRowContext(ctx, `SELECT revisao, estado FROM snapshot WHERE id = 1`).Scan(&revisao, &bruto); err != nil {
		return Estado{}, erroDeBanco("ler snapshot", err)
	}
	e := estadoVazio()
	d := json.NewDecoder(bytes.NewReader([]byte(bruto)))
	d.DisallowUnknownFields()
	if err := d.Decode(&e); err != nil {
		return Estado{}, invalido("snapshot ilegível: %v", err)
	}
	if e.Revisao != revisao {
		return Estado{}, invalido("snapshot diz revisão %d e a coluna diz %d", e.Revisao, revisao)
	}
	if e.Bots == nil || e.Acoes == nil || e.Tentativas == nil || e.Efeitos == nil || e.Entregas == nil || !e.mapasDeDominio() {
		return Estado{}, invalido("snapshot sem os mapas de bots, ações, tentativas, efeitos, entregas ou do domínio de casos")
	}
	if err := validarEstado(e); err != nil {
		return Estado{}, fmt.Errorf("snapshot gravado não passa na validação: %w", err)
	}
	return e, nil
}

// versaoDe lê o user_version; arquivo que não é SQLite vira ErrSchema.
func versaoDe(ctx context.Context, q consulta) (int, error) {
	var versao int
	if err := q.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&versao); err != nil {
		if ocupado(err) {
			return 0, erroDeBanco("ler versão do schema", err)
		}
		return 0, fmt.Errorf("%w: não deu para ler a versão: %v", ErrSchema, err)
	}
	return versao, nil
}

// erroDeVersao explica a versão encontrada e a que este binário conhece.
func erroDeVersao(caminho string, versao int) error {
	if versao == 0 {
		return fmt.Errorf("%w: %s não tem schema do ecossistema (versão 0)", ErrSchema, caminho)
	}
	return fmt.Errorf("%w: arquivo na versão %d, este binário conhece a %d e não migra sozinho; o arquivo não foi alterado",
		ErrSchema, versao, versaoSchema)
}

// conferirArquivo exige arquivo regular sem acesso para grupo e outros.
func conferirArquivo(caminho string) error {
	info, err := os.Lstat(caminho)
	if err != nil {
		return fmt.Errorf("ecossistema: banco: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("ecossistema: %s não é arquivo regular", caminho)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("%w: arquivo %s está %04o, precisa ser 0600", ErrPermissao, caminho, info.Mode().Perm())
	}
	return nil
}

// dsn monta o endereço do driver. Escrita usa BEGIN IMMEDIATE; leitura abre
// com mode=ro, que não cria arquivo.
func dsn(caminho string, somenteLeitura bool, esperaMs int) string {
	base := "file:" + (&url.URL{Path: caminho}).EscapedPath() +
		fmt.Sprintf("?_pragma=busy_timeout(%d)", esperaMs)
	if somenteLeitura {
		return base + "&mode=ro"
	}
	return base + "&_txlock=immediate"
}

// ocupado diz se o erro é de trava do SQLite (BUSY ou LOCKED).
func ocupado(err error) bool {
	var se *sqlite.Error
	if !errors.As(err, &se) {
		return false
	}
	codigo := se.Code() & 0xff
	return codigo == 5 || codigo == 6
}

// erroDeBanco embrulha o erro do driver, marcando trava como ErrOcupado.
func erroDeBanco(oQue string, err error) error {
	if ocupado(err) {
		return fmt.Errorf("%w: %s: %v", ErrOcupado, oQue, err)
	}
	return fmt.Errorf("ecossistema: %s: %w", oQue, err)
}
