package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/thedevsaddam/renderer"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var rnd *renderer.Render
var db *mongo.Collection

const (
	mongoURI       string = "mongodb://localhost:27017/"
	dbName         string = "demo_todo"
	collectionName string = "todo"
	port           string = ":9000"
)

type (
	todoModel struct {
		ID        primitive.ObjectID `bson:"_id,omitempty"`
		Title     string             `bson:"title"`
		Completed bool               `bson:"completed"`
		CreatedAt time.Time          `bson:"createdAt"`
	}
	todo struct {
		ID        string    `json:"id"`
		Title     string    `json:"title"`
		Completed bool      `json:"completed"`
		CreatedAt time.Time `json:"created_at"`
	}
)

func checkErr(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func init() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(mongoURI))
	if err != nil {
		log.Fatal("Mongo connected unsucessfull ", err)
	}

	if err := client.Ping(ctx, nil); err != nil {
		log.Fatal("Mongo ping failed", err)
	}

	db = client.Database(dbName).Collection(collectionName)
	log.Println("MongoDB connected")
}

// func init() {
// 	rnd = renderer.New()
// 	sess, err := mgo.Dial(mongoURI)
// 	checkErr(err)
// 	sess.SetMode(mgo.Monotonic, true)
// 	db = sess.DB(dbName)
// }

func main() {
	fmt.Println("Todo list")
	rnd = renderer.New()
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Get("/", homeHandler)
	r.Mount("/todo", todoHandlers())

	// srv := &http.Server{
	// 	Addr:         port,
	// 	Handler:      r,
	// 	ReadTimeout:  60 * time.Second,
	// 	WriteTimeout: 60 * time.Second,
	// 	IdleTimeout:  60 * time.Second,
	// }

	// go func() {
	// 	log.Println("listening on port", port)
	// 	if err := srv.ListenAndServe(); err != nil {
	// 		log.Println(err)
	// 	}
	// }()
log.Println("Listening on", port)
log.Fatal(http.ListenAndServe(port, r))
}

func todoHandlers() http.Handler {
	rg := chi.NewRouter()
	rg.Group(func(r chi.Router) {
		r.Get("/", fetchTodos)
		r.Post("/", createTodo)
		r.Put("/{id}", updateTodo)
		r.Delete("/{id}", deleteTodo)
	})
	return rg
}

func homeHandler(w http.ResponseWriter, r *http.Request) {
	err := rnd.Template(w, http.StatusOK, []string{"static/home.tpl"}, nil)
	checkErr(err)
}

func fetchTodos(w http.ResponseWriter, r *http.Request) {
	todos := []todoModel{}

	cur, err := db.Find(context.Background(), bson.M{})
	if err != nil {
		rnd.JSON(w, http.StatusProcessing, renderer.M{
			"message": "Failed tp fetch todo",
			"error":   err,
		})
	}
	defer cur.Close(context.Background())
	if err:= cur.All(context.Background(),&todos);err!= nil{
		rnd.JSON(w,http.StatusInternalServerError,renderer.M{
			"error":err.Error(),
		})
	}

	todolist := []todo{}
	

	for _, t := range todos {
		todolist = append(todolist, todo{
			ID:        t.ID.Hex(),
			Title:     t.Title,
			Completed: false,
			CreatedAt: time.Now(),
		})
	}
	rnd.JSON(w, http.StatusOK, renderer.M{
		"data": todolist,
	})
}

func createTodo(w http.ResponseWriter, r *http.Request) {
	var task todo
	err := json.NewDecoder(r.Body).Decode(&task)
	if err != nil {
		rnd.JSON(w, http.StatusProcessing, renderer.M{
			"message": "non decodable",
			"error":   err,
		})
	}

	if task.Title == "" {
		rnd.JSON(w, http.StatusBadRequest, renderer.M{
			"message": "The title can't be empty",
		})
		return
	}

	taskDB := todoModel{
		ID:        primitive.NewObjectID(),
		Title:     task.Title,
		Completed: task.Completed,
		CreatedAt: task.CreatedAt,
	}

	_, err = db.InsertOne(context.Background(), &taskDB)
	if err != nil {
		rnd.JSON(w, http.StatusProcessing, renderer.M{
			"message": "Failed to save the task",
			"error":   err,
		})
		return
	}

	rnd.JSON(w, http.StatusCreated, renderer.M{
		"message": "the task has been added",
		"todo_id": taskDB.ID.Hex(),
	})
}

func deleteTodo(w http.ResponseWriter, r *http.Request) {

	id := chi.URLParam(r, "id")

	objID,err := primitive.ObjectIDFromHex(id) 
	if err!=nil{
		rnd.JSON(w, http.StatusBadRequest, renderer.M{
			"message": "No such id in the data base",
		})
		return
	}

	result, err := db.DeleteOne(context.Background(), bson.M{"_id":objID})
	if err != nil {
		rnd.JSON(w, http.StatusProcessing, renderer.M{
			"message": "Failed to delete the message",
			"error":   err,
		})
		return
	}
	if result.DeletedCount == 0 {
		rnd.JSON(w, http.StatusNotFound, renderer.M{
			"message": "Todo not found",
		})
		return
	}
	rnd.JSON(w, http.StatusOK, renderer.M{
		"message": "todo deleted successfully",
	})

}

func updateTodo(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	objID,err := primitive.ObjectIDFromHex(id) 
	if err!=nil {
		rnd.JSON(w, http.StatusBadRequest, renderer.M{
			"message": "no such id in the data base",
		})
		return
	}
	var task todo
	err = json.NewDecoder(r.Body).Decode(&task)
	if err != nil {
		rnd.JSON(w, http.StatusBadRequest, renderer.M{
			"message": "Not able to decode the data",
		})
		return
	}

	_, err = db.UpdateByID(
		context.Background(),
		bson.M{"_id": objID},
		bson.M{"title": task.Title, "Completed": task.Completed},
	)
	if err != nil {
		rnd.JSON(w, http.StatusProcessing, renderer.M{
			"message": "Failed to update the task",
			"Error":   err,
		})
		return
	}

}
