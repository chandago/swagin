package router

import (
	"bytes"
	"container/list"
	"fmt"
	"log"
	"net/http"
	"os"
	"reflect"
	"runtime"
	"strings"

	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"

	"github.com/gin-gonic/gin"
	"github.com/long2ice/swagin/security"
	"github.com/mcuadros/go-defaults"
)

type Model any
type ErrorHandlerFunc func(ctx *gin.Context, err error, status int)

type Router struct {
	Handlers            *list.List
	Path                string
	Method              string
	Summary             string
	Description         string
	Deprecated          bool
	RequestContentType  string
	ResponseContentType string
	Tags                []string
	API                 gin.HandlerFunc
	Model               Model
	OperationID         string
	Exclude             bool
	Securities          []security.ISecurity
	Response            Response
}

const requestKey = "request"

const MIMEPROTOBUF2 = "application/protobuf"

var validate = validator.New()

func BindModel(model interface{}) gin.HandlerFunc {
	return func(c *gin.Context) {
		req := reflect.New(reflect.TypeOf(model).Elem()).Interface()
		if err := c.ShouldBindHeader(req); err != nil {
			stack := strings.ReplaceAll(strings.TrimSpace(stack(3)), "\n", "\\n")
			log.Printf("ERROR calling ShouldBindHeader: %v [%s]", err, stack)
			log.Panic(err)
		}
		if err := CookiesParser(c, req); err != nil {
			stack := strings.ReplaceAll(strings.TrimSpace(stack(3)), "\n", "\\n")
			log.Printf("ERROR calling CookieParser: %v [%s]", err, stack)
			log.Panic(err)
		}
		if err := c.ShouldBindWith(req, Query); err != nil {
			stack := strings.ReplaceAll(strings.TrimSpace(stack(3)), "\n", "\\n")
			log.Printf("ERROR calling ShouldBindWith: %v [%s]", err, stack)
			log.Panic(err)
		}
		if c.Request.Method == http.MethodPost || c.Request.Method == http.MethodPut {
			contentType := c.Request.Header.Get("Content-Type")
			// remove content type part after semicolon
			parts := strings.Split(contentType, ";")
			if len(parts) > 1 {
				contentType = parts[0]
			}
			switch contentType {
			case binding.MIMEMultipartPOSTForm:
				if err := c.ShouldBindWith(req, binding.FormMultipart); err != nil {
					BadRequest(c, "Could not bind request with content type multipart/form-data", err)
					return
				}
			case binding.MIMEJSON:
				if err := c.ShouldBindWith(req, binding.JSON); err != nil {
					BadRequest(c, "Could not bind request with content type application/json", err)
					return
				}
			case binding.MIMEXML:
				if err := c.ShouldBindWith(req, binding.XML); err != nil {
					BadRequest(c, "Could not bind request with content type application/xml", err)
					return
				}
			case binding.MIMEPOSTForm:
				if err := c.ShouldBindWith(req, binding.Form); err != nil {
					BadRequest(c, "Could not bind request with content type application/x-www-form-urlencoded", err)
					return
				}
			case binding.MIMEYAML:
				if err := c.ShouldBindWith(req, binding.YAML); err != nil {
					BadRequest(c, "Could not bind request with content type application/yaml", err)
					return
				}
			case binding.MIMEPROTOBUF:
				if err := c.ShouldBindWith(req, binding.ProtoBuf); err != nil {
					BadRequest(c, "Could not bind request with content type application/x-protobuf", err)
					return
				}
			case MIMEPROTOBUF2:
				if err := c.ShouldBindWith(req, binding.ProtoBuf); err != nil {
					BadRequest(c, "Could not bind request with content type application/protobuf", err)
					return
				}
			case binding.MIMEMSGPACK:
				if err := c.ShouldBindWith(req, binding.MsgPack); err != nil {
					BadRequest(c, "Could not bind request with content type application/msgpack", err)
					return
				}
			}
		}
		if err := c.ShouldBindUri(req); err != nil {
			BadRequest(c, "Could not bind URI", err)
			return
		}
		defaults.SetDefaults(req)
		if err := validate.Struct(req); err != nil {
			BadRequest(c, "Could not validate data", err)
			return
		}
		c.Set(requestKey, req)
		c.Next()
	}
}

func (router *Router) GetHandlers() []gin.HandlerFunc {
	var handlers []gin.HandlerFunc
	for _, s := range router.Securities {
		handlers = append(handlers, s.Authorize)
	}
	for h := router.Handlers.Front(); h != nil; h = h.Next() {
		if f, ok := h.Value.(gin.HandlerFunc); ok {
			handlers = append(handlers, f)
		}
	}
	handlers = append(handlers, router.API)
	return handlers
}

func NewX(f gin.HandlerFunc, options ...Option) *Router {
	r := &Router{
		Handlers: list.New(),
		Response: make(Response),
		API: func(ctx *gin.Context) {
			f(ctx)
		},
	}
	for _, option := range options {
		option(r)
	}
	return r
}
func New[T Model, F func(c *gin.Context, req T)](f F, options ...Option) *Router {
	var model T
	h := BindModel(&model)
	r := &Router{
		Handlers: list.New(),
		Response: make(Response),
		API: func(ctx *gin.Context) {
			req, ok := ctx.Get(requestKey)
			if !ok {
				log.Panic("Could not get request from context")
			}
			f(ctx, *(req.(*T)))
		},
		Model: model,
	}
	for _, option := range options {
		option(r)
	}

	r.Handlers.PushBack(h)
	return r
}
func (router *Router) WithSecurity(securities ...security.ISecurity) *Router {
	Security(securities...)(router)
	return router
}
func (router *Router) WithResponses(response Response) *Router {
	Responses(response)(router)
	return router
}
func (router *Router) WithHandlers(handlers ...gin.HandlerFunc) *Router {
	Handlers(handlers...)(router)
	return router
}
func (router *Router) WithTags(tags ...string) *Router {
	Tags(tags...)(router)
	return router
}
func (router *Router) WithSummary(summary string) *Router {
	Summary(summary)(router)
	return router
}
func (router *Router) WithDescription(description string) *Router {
	Description(description)(router)
	return router
}
func (router *Router) WithDeprecated() *Router {
	Deprecated()(router)
	return router
}
func (router *Router) WithOperationID(ID string) *Router {
	OperationID(ID)(router)
	return router
}
func (router *Router) WithExclude() *Router {
	Exclude()(router)
	return router
}
func (router *Router) WithContentType(contentType string, contentTypeType ContentTypeType) *Router {
	ContentType(contentType, contentTypeType)(router)
	return router
}

func BadRequest(ctx *gin.Context, text string, err error) {
	ctx.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": text + ": " + err.Error()})
}

////////////////////////////// STACK TRACE STUFF ///////////////////////////////

var (
	dunno     = []byte("???")
	centerDot = []byte("·")
	dot       = []byte(".")
	slash     = []byte("/")
)

// stack returns a nicely formatted stack frame, skipping skip frames
func stack(skip int) string {
	buf := new(bytes.Buffer) // the returned data
	// as we loop, we open files and read them. These variables record the currently loaded file
	var lines [][]byte
	var lastFile string
	for i := skip; ; i++ { // Skip the expected number of frames
		pc, file, line, ok := runtime.Caller(i)
		if !ok {
			break
		}
		// print this much at least, if we can't find the source, it won't show
		fmt.Fprintf(buf, "%s:%d (0x%x)\n", file, line, pc)
		if file != lastFile {
			data, err := os.ReadFile(file)
			if err != nil {
				continue
			}
			lines = bytes.Split(data, []byte{'\n'})
			lastFile = file
		}
		fmt.Fprintf(buf, "\t%s: %s\n", function(pc), source(lines, line))
	}
	return buf.String()
}

// source returns a space-trimmed slice of the n'th line.
func source(lines [][]byte, n int) []byte {
	n-- // in stack trace, lines are 1-indexed but our array is 0-indexed
	if n < 0 || n >= len(lines) {
		return dunno
	}
	return bytes.TrimSpace(lines[n])
}

// function returns, if possible, the name of the function containing the PC.
func function(pc uintptr) []byte {
	fn := runtime.FuncForPC(pc)
	if fn == nil {
		return dunno
	}
	name := []byte(fn.Name())
	// The name includes the path name to the package, which is unnecessary
	// since the file name is already included.  Plus, it has center dots.
	// That is, we see
	//	runtime/debug.*T·ptrmethod
	// and want
	//	*T.ptrmethod
	// Also the package path might contain dot (e.g. code.google.com/...),
	// so first eliminate the path prefix
	if lastSlash := bytes.LastIndex(name, slash); lastSlash >= 0 {
		name = name[lastSlash+1:]
	}
	if period := bytes.Index(name, dot); period >= 0 {
		name = name[period+1:]
	}
	name = bytes.ReplaceAll(name, centerDot, dot)
	return name
}
