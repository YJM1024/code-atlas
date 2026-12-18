// Command atlas serves the local workspace and controls it using the public API.
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"codeatlas/internal/analysis"
	"codeatlas/internal/app"
	"codeatlas/internal/resource"
)

const help = `代码图谱 · 本地工作区
  atlas serve [-addr 127.0.0.1:8080] [-data .atlas] [-web web/dist] [-lan 私有IP:8443]
  SDK 可选参数 -sdk -sdk-python 绝对路径 -sdk-worker 绝对路径 [-sdk-tools 32] [-sdk-task-usd 0.20] [-sdk-run-usd 0.40]
  atlas index < 本地清单.jsonl（仅本地镜像，离线索引）
  atlas backup -data 工作区 -out 新文件
  atlas restore -from 备份文件 -data 全新目录
  atlas state [-since 0]
  atlas wait -scenario ID [-timeout 5m] [-check ID]
  atlas <操作> [-scenario ID] [-revision N] [-request ID] [-json 文件或 -]
  atlas health | export -scenario ID -fact ID
操作
  environment create advance preview run pause resume retry rollback change
  comment resolve monitor check recheck approve deny allow
参数
  -json           仅填动作所需字段，也可使用标准输入
  -reason -stage  回滚或需求变更
  -digest         负责人审阅后确认的候选摘要
  -interval       监控秒数，0 停用
  -target -fact -text -check  评论、授权或检查定位
  -token-file     本机负责人密钥路径，仅用于获准的人工作用
  -url            服务地址，默认 http://127.0.0.1:8080
普通访问可设置 ATLAS_TOKEN。仓库只读镜像用 ATLAS_MIRRORS。标准输出为 JSON。
有副作用的操作需携带明确 revision，重放必须沿用 request 和相同参数。`

func serve(args []string) error {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := flags.String("addr", "127.0.0.1:8080", "本机监听")
	lan := flags.String("lan", "", "额外的私有 IPv4:端口，HTTPS，令牌见数据目录 editor.key")
	dir := flags.String("data", ".atlas", "数据目录")
	web := flags.String("web", "web/dist", "静态页面")
	endpoint := flags.String("model-url", "", "本地 chat completions 服务，接收问题、输入与授权的分析观察")
	sdkFlags := registerSDK(flags)
	modelName := flags.String("model", "", "可选本地模型名称")
	if err := flags.Parse(args); err != nil {
		return err
	}
	host, _, err := net.SplitHostPort(*addr)
	if err != nil || !app.Local(host) {
		return errors.New("只允许本机回环地址")
	}
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	model, err := ranker(*endpoint, *modelName)
	if err != nil {
		return err
	}
	options, err := sdkFlags.options(model != nil)
	if err != nil {
		return err
	}
	var staticBuild string
	if model == nil && options == nil {
		if path, e := os.Executable(); e == nil {
			if bin, e := os.Open(path); e == nil {
				h := sha256.New()
				if _, e = io.Copy(h, bin); e == nil {
					staticBuild = hex.EncodeToString(h.Sum(nil))
				}
				bin.Close()
			}
		}
	}
	store, err := app.Open(*dir, app.APIs{SDK: options, LocalModel: model != nil, StaticBuild: staticBuild, Acquire: resource.Acquire, Release: resource.Release, Changes: resource.Changes, Analyze: func(ctx context.Context, in analysis.Request) (analysis.Result, error) {
		in.Model = model
		return analysis.Analyze(ctx, in)
	}})
	if err != nil {
		return err
	}
	defer store.Close()
	if *lan != "" {
		token, err := editorKey(*dir)
		if err != nil {
			return err
		}
		peer, err := serveLAN(*lan, *dir, store.Handler(*web, token))
		if err != nil {
			return err
		}
		defer peer.Close()
	}
	server := &http.Server{Handler: store.Handler(*web, os.Getenv("ATLAS_TOKEN")), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 4 * time.Minute, IdleTimeout: 60 * time.Second}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	go func() { <-ctx.Done(); _ = server.Close() }()
	fmt.Fprintf(os.Stderr, "代码图谱 http://%s · 本地负责人密钥保存在 %s\n", listener.Addr(), filepath.Join(*dir, "owner.key"))
	if err = server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
func client(op string, args []string) error {
	flags := flag.NewFlagSet(op, flag.ContinueOnError)
	base := flags.String("url", "http://127.0.0.1:8080", "服务地址")
	tokenFile := flags.String("token-file", "", "负责人密钥路径")
	timeout := flags.Duration("timeout", 5*time.Minute, "等待上限")
	since := flags.Int("since", 0, "事件偏移")
	source := flags.String("json", "", "动作 JSON")
	var a app.Action
	flags.StringVar(&a.Scenario, "scenario", "", "场景 ID")
	flags.StringVar(&a.RequestID, "request", "", "请求 ID")
	flags.IntVar(&a.Revision, "revision", 0, "场景修订")
	flags.StringVar(&a.Reason, "reason", "", "原因")
	flags.StringVar(&a.Text, "text", "", "正文")
	flags.StringVar(&a.Fact, "fact", "", "事实 ID")
	flags.StringVar(&a.Target, "target", "", "选区")
	flags.StringVar(&a.Digest, "digest", "", "人工确认的摘要")
	flags.IntVar(&a.Stage, "stage", 0, "阶段")
	flags.IntVar(&a.Interval, "interval", 0, "监控间隔秒")
	flags.StringVar(&a.Check, "check", "", "检查 ID")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("不支持位置参数，请用 -json")
	}
	u, err := url.Parse(*base)
	if err != nil || !app.Local(u.Host) || u.Scheme != "http" || u.User != nil {
		return errors.New("无效本地 URL")
	}
	token := os.Getenv("ATLAS_TOKEN")
	if *tokenFile != "" {
		b, err := os.ReadFile(*tokenFile)
		if err != nil {
			return err
		}
		token = strings.TrimSpace(string(b))
	}
	if *source != "" {
		var reader io.Reader = os.Stdin
		if *source != "-" {
			f, err := os.Open(*source)
			if err != nil {
				return err
			}
			defer f.Close()
			reader = f
		}
		dec := json.NewDecoder(bufio.NewReader(reader))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&a); err != nil {
			return err
		}
		if dec.Decode(new(any)) != io.EOF {
			return errors.New("只接受一个 JSON 动作")
		}
	}
	if a.RequestID == "" {
		var b [16]byte
		if _, err = rand.Read(b[:]); err != nil {
			return err
		}
		a.RequestID = hex.EncodeToString(b[:])
	}
	a.Op = op
	if op == "wait" && a.Scenario == "" && a.Check == "" {
		return errors.New("等待需指定 -scenario 或 -check")
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	httpClient := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for {
		method, path := http.MethodPost, "/api/action"
		data, err := json.Marshal(a)
		if err != nil {
			return err
		}
		if op == "state" || op == "wait" {
			method = http.MethodGet
			path = fmt.Sprintf("/api/state?since=%d", *since)
			data = nil
		}
		switch op {
		case "health":
			method, path, data = http.MethodGet, "/api/health", nil
		case "export":
			if a.Scenario == "" || a.Fact == "" {
				return errors.New("导出需要 -scenario 和 -fact")
			}
			method, path, data = http.MethodGet, "/api/facts/"+url.PathEscape(a.Scenario)+"/"+url.PathEscape(a.Fact), nil
		}
		req, err := http.NewRequestWithContext(ctx, method, strings.TrimSuffix(*base, "/")+path, bytes.NewReader(data))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Atlas-Client", "cli")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := httpClient.Do(req)
		if err != nil {
			return fmt.Errorf("request %s: %w", a.RequestID, err)
		}
		b, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil {
			return err
		}
		if res.StatusCode != 200 {
			return errors.New(strings.TrimSpace(string(b)))
		}
		if op == "wait" {
			var st app.State
			if err = json.Unmarshal(b, &st); err != nil {
				return err
			}
			status := ""
			if a.Check != "" {
				for _, c := range st.Checks {
					if c.ID == a.Check {
						status = c.Status
					}
				}
			} else {
				for _, s := range st.Scenarios {
					if s.ID == a.Scenario && s.Run != nil {
						status = s.Run.Status
					}
				}
			}
			if status == "" {
				return errors.New("运行或检查不存在")
			}
			if status == "running" || status == "checking" || status == "analyzing" {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(350 * time.Millisecond):
					continue
				}
			}
			if status == "failed" || status == "paused" || status == "stale" || status == "pending" {
				os.Stdout.Write(b)
				return fmt.Errorf("运行或检查需要处理（%s），详见状态", status)
			}
		}
		_, err = os.Stdout.Write(b)
		return err
	}
}
func archive(op string, args []string) error {
	fs := flag.NewFlagSet(op, flag.ContinueOnError)
	dir := fs.String("data", "", "工作区目录")
	flagName := "out"
	if op == "restore" {
		flagName = "from"
	}
	path := fs.String(flagName, "", "备份文件")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dir == "" || *path == "" || fs.NArg() != 0 {
		return errors.New("必须指定 -data 和 -" + flagName)
	}
	run := app.Backup
	a, b := *dir, *path
	if op == "restore" {
		run = app.Restore
		a, b = b, a
	}
	sum, err := run(a, b)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]string{"action": op, "snapshot_sha256": sum})
}
func main() {
	if len(os.Args) < 2 || os.Args[1] == "help" || os.Args[1] == "--help" {
		fmt.Println(help)
		return
	}
	var err error
	if os.Args[1] == "index" {
		err = runIndex(context.Background(), os.Stdin, os.Stdout)
	} else if os.Args[1] == "serve" {
		err = serve(os.Args[2:])
	} else if os.Args[1] == "backup" || os.Args[1] == "restore" {
		err = archive(os.Args[1], os.Args[2:])
	} else {
		err = client(os.Args[1], os.Args[2:])
	}
	if err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
