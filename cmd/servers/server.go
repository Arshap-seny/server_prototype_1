package servers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	_ "strconv"
	_ "sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/kabukky/httpscerts"
	_ "github.com/lib/pq"
)

func Server1() {
	//инициализируем БД
	conStr = "host=localhost port=5432 user=postgres password=1111 dbname=uchet_finansov sslmode=disable"
	initDB()
	defer db.Close()

	//проверяем наличие сертификатов
	err := httpscerts.Check("cert.pem", "key.pem")
	if err != nil {
		//генерируем если их нет
		err = httpscerts.Generate("cert.pem", "key.pem", "localhost:8443")
		if err != nil {
			fmt.Println("Ошибка: не можем сгенерировать https сертификат.")
			return
		}
		fmt.Println("сгенерированы новые сертификаты")
	}

	//мультиплексер
	mux := http.NewServeMux()

	mux.HandleFunc("POST /users/create", userCreate)
	mux.HandleFunc("POST /users/authorization", userAuthorization)
	mux.HandleFunc("POST /wallet/create", Auth(walletCreate))
	mux.HandleFunc("POST /wallet/percentage/create", Auth(percentageCreate))
	mux.HandleFunc("PUT /wallet/percentage/change", Auth(percentageChange))
	mux.HandleFunc("PUT /wallet/recalculation", Auth(walletRecalculationHandler))
	mux.HandleFunc("DELETE /wallet", Auth(walletDelete))
	mux.HandleFunc("DELETE /wallet/percentage", Auth(percentageDelete))
	mux.HandleFunc("GET /wallets", Auth(getWallets))
	mux.HandleFunc("POST /wallet", Auth(getWallet))

	//запуск сервера
	log.Fatal(http.ListenAndServeTLS("0.0.0.0:8443", "cert.pem", "key.pem", mux))
}

var (
	db     *sql.DB
	conStr string
	jwtKey = []byte("secretkey") //секретный ключ для подписания токена
	//mu sync.RWMutex
)

type User struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type Claims struct {
	UserID int `json:"userid"`
	jwt.RegisteredClaims
}

type errJSON struct {
	Errcode    int    `json:"errcode"`
	Errmessage string `json:"errmessage"`
}

type dataRecalculation struct {
	Idwallet   int     `json:"idwallet"`
	NewSizerub float64 `json:"newsizewalletrub"`
}

func initDB() {
	var err error
	db, err = sql.Open("postgres", conStr)
	if err != nil {
		fmt.Println(err)
	}
	err = db.Ping()
	if err != nil {
		fmt.Println(err)
	}
}

func GenerateToken(userid int) (string, error) {
	claims := Claims{ //заполняем структуру, которую хотим закодировать в токен
		UserID: userid,
		RegisteredClaims: jwt.RegisteredClaims{
			//кто выдал
			Issuer: "test",
			//срок действия
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(72 * time.Hour)),
		},
	}
	//создаем токен
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	//возвращаем подписанный нашим ключем
	return token.SignedString(jwtKey)
}

func CustomError(w http.ResponseWriter, errCustCode int, errCode int, message string) {
	print(message)
	response := errJSON{Errcode: errCustCode, Errmessage: message}
	jsonBytes, _ := json.Marshal(response)
	w.Header().Set("Content-Type", "application/json")
	http.Error(w, "", errCode)
	w.Write(jsonBytes)
}

func Auth(next func(w http.ResponseWriter, r *http.Request, userID int)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		//извлекаем токен из заголовка
		tokenString := r.Header.Get("Authorization")
		if tokenString == "" {
			CustomError(w, 6, http.StatusUnauthorized, "токен отсутствует")
			return
		}
		token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
			return jwtKey, nil
		})
		if err != nil {
			fmt.Println(err)
			CustomError(w, 0, http.StatusUnauthorized, "ошибка")
			return
		}
		//раскодируем токен в структуру
		claims, ok := token.Claims.(*Claims)
		if !(ok && token.Valid) {
			CustomError(w, 5, http.StatusUnauthorized, "Недействительный токен")
			return
		}
		//проверяем, существует ли пользователь
		var exists bool
		err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM users WHERE id = $1)", claims.UserID).Scan(&exists)
		if err != nil {
			fmt.Println(err)
			CustomError(w, 4, http.StatusConflict, "ошибка поиска пользователя")
			return
		}
		//если не существует
		if !exists {
			CustomError(w, 5, http.StatusUnauthorized, "Недействительный токен")
			return
		}
		//если ошибок не было выдываем следующую функцию
		next(w, r, claims.UserID)
	}
}

////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

func getWallet(w http.ResponseWriter, r *http.Request, userId int) {
	type dataPercentage struct {
		PercentageName     string  `json:"percentagename"`
		SizePercentageRub  float32 `json:"sizepercentagerub"`
		SizePercentagePerc float32 `json:"sizepercentageperc"`
		ProfitMonthRub     float32 `json:"profitmonthrub"`
		ProfitMonthPerc    float32 `json:"profitmonthperc"`
		ProfitYearRub      float32 `json:"profityearrub"`
		ProfitYearPerc     float32 `json:"profityearperc"`
		ProfitAllTimeRub   float32 `json:"profitalltimerub"`
		ProfitAllTimePerc  float32 `json:"profitalltimeperc"`
	}
	type wallet struct {
		Id                int     `json:"id"`
		SizeRub           float32 `json:"size"`
		ProfitMonthRub    float32 `json:"profitmonthrub"`
		ProfitMonthPerc   float32 `json:"profitmonthperc"`
		ProfitYearRub     float32 `json:"profityearrub"`
		ProfitYearPerc    float32 `json:"profityearperc"`
		ProfitAllTimeRub  float32 `json:"profitalltimerub"`
		ProfitAllTimePerc float32 `json:"profitalltimeperc"`
	}
	var dataWallet struct {
		Wallet     wallet           `json:"wallet"`
		Precentage []dataPercentage `json:"precentage"`
	}
	var importData struct {
		Idwallet int `json:"idwallet"`
	}
	//декодируем полученный json
	err := json.NewDecoder(r.Body).Decode(&importData)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 3, http.StatusBadRequest, "невозможно прочитать JSON")
		return
	}
	//проверяем наличие прав
	var existsWallet bool
	err = db.QueryRow(`SELECT EXISTS (SELECT 1 FROM wallet_owners WHERE id_user = $1 AND id_wallet = $2)`, userId, importData.Idwallet).Scan(&existsWallet)
	if err != nil || !existsWallet { //если нет прав или проверка не пройдена
		fmt.Println(err)
		CustomError(w, 8, http.StatusConflict, "не удалось получить доступ")
		return
	}
	//получаем данные каждой доли в этом кошельке
	rows1, err := db.Query(`SELECT name_percentage, percentage_rub, profit_month_rub, profit_month_perc, profit_year_rub, profit_year_perc, profit_all_time_rub, profit_all_time_perc, percentage_perc 
	FROM wallet_percentage WHERE id_wallet = $1`, importData.Idwallet)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 0, http.StatusInternalServerError, "ошибка")
		return
	}
	defer rows1.Close()
	for rows1.Next() {
		var namePercentage string
		var percentageRub float32
		var profitMonthRub float32
		var profitMonthPerc float32
		var profitYearRub float32
		var profitYearPerc float32
		var profitAllTimeRub float32
		var profitAllTimePerc float32
		var percentagePerc float32
		err = rows1.Scan(&namePercentage, &percentageRub, &profitMonthRub, &profitMonthPerc, &profitYearRub, &profitYearPerc, &profitAllTimeRub, &profitAllTimePerc, &percentagePerc)
		if err != nil {
			fmt.Println(err)
			CustomError(w, 0, http.StatusInternalServerError, "ошибка")
			return
		}
		dataWallet.Precentage = append(dataWallet.Precentage, dataPercentage{PercentageName: namePercentage, SizePercentageRub: percentageRub, ProfitMonthRub: profitMonthRub, ProfitMonthPerc: profitMonthPerc, ProfitYearRub: profitYearRub, ProfitYearPerc: profitYearPerc, ProfitAllTimeRub: profitAllTimeRub, SizePercentagePerc: percentagePerc * 100})
	}

	//получаем информацию о данном кошельке
	rows2, err := db.Query(`SELECT size, profit_month_rub, profit_month_perc, profit_year_rub, profit_year_perc, profit_all_time_rub, profit_all_time_perc 
	FROM wallet WHERE id = $1`, importData.Idwallet)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 0, http.StatusInternalServerError, "ошибка")
		return
	}
	defer rows2.Close()
	for rows2.Next() {
		err = rows2.Scan(&dataWallet.Wallet.SizeRub, &dataWallet.Wallet.ProfitMonthRub, &dataWallet.Wallet.ProfitMonthPerc, &dataWallet.Wallet.ProfitYearRub, &dataWallet.Wallet.ProfitYearPerc, &dataWallet.Wallet.ProfitAllTimeRub, &dataWallet.Wallet.ProfitAllTimePerc)
		if err != nil {
			fmt.Println(err)
			CustomError(w, 0, http.StatusInternalServerError, "ошибка")
			return
		}
	}
	dataWallet.Wallet.Id = importData.Idwallet

	//кодируем в json и отправляем клиенту
	jsonBytes, err := json.Marshal(dataWallet)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 0, http.StatusInternalServerError, "ошибка")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(jsonBytes)
}

func getWallets(w http.ResponseWriter, r *http.Request, userId int) {
	type Wallet struct {
		ID                int     `json:"id"`
		Size              float32 `json:"size"`
		ProfitMonthRub    float32 `json:"profitmonthrub"`
		ProfitMonthPerc   float32 `json:"profitmonthperc"`
		ProfitYearRub     float32 `json:"profityearrub"`
		ProfitYearPerc    float32 `json:"profityearperc"`
		ProfitAllTimeRub  float32 `json:"profitalltimerub"`
		ProfitAllTimePerc float32 `json:"profitalltimeperc"`
	}
	type OutsidePercentage struct {
		IDWallet          int     `json:"idwallet"`
		PercentageName    string  `json:"percentagename"`
		SizePercentage    float32 `json:"sizepercentage"`
		ProfitMonthRub    float32 `json:"profitmonthrub"`
		ProfitMonthPerc   float32 `json:"profitmonthperc"`
		ProfitYearRub     float32 `json:"profityearrub"`
		ProfitYearPerc    float32 `json:"profityearperc"`
		ProfitAllTimeRub  float32 `json:"profitalltimerub"`
		ProfitAllTimePerc float32 `json:"profitalltimeperc"`
	}
	var dataWallets struct {
		Wallet            []Wallet            `json:"wallet"`
		OutsidePercentage []OutsidePercentage `json:"outsidepercentage"`
	}
	//получаем номера всех кошельков, которые доступны данному пользователю
	rows1, err := db.Query(`SELECT id_wallet FROM wallet_owners WHERE id_user = $1`, userId)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 0, http.StatusInternalServerError, "ошибка")
		return
	}
	defer rows1.Close()
	for rows1.Next() {
		var idWallet int
		err = rows1.Scan(&idWallet)
		if err != nil {
			fmt.Println(err)
			CustomError(w, 0, http.StatusInternalServerError, "ошибка")
			return
		}
		dataWallets.Wallet = append(dataWallets.Wallet, Wallet{ID: idWallet})
	}
	//получаем данные каждого кошелька
	for ind, zn := range dataWallets.Wallet {
		rows2, err := db.Query(`SELECT size, profit_month_rub, profit_month_perc, profit_year_rub, profit_year_perc, profit_all_time_rub, profit_all_time_perc
		FROM wallet WHERE id = $1`, zn.ID)
		if err != nil {
			fmt.Println(err)
			CustomError(w, 0, http.StatusInternalServerError, "ошибка")
			return
		}
		defer rows2.Close()
		if rows2.Next() {
			err = rows2.Scan(&dataWallets.Wallet[ind].Size, &dataWallets.Wallet[ind].ProfitMonthRub, &dataWallets.Wallet[ind].ProfitMonthPerc, &dataWallets.Wallet[ind].ProfitYearRub, &dataWallets.Wallet[ind].ProfitYearPerc, &dataWallets.Wallet[ind].ProfitAllTimeRub, &dataWallets.Wallet[ind].ProfitAllTimePerc)
			if err != nil {
				fmt.Println(err)
				CustomError(w, 0, http.StatusInternalServerError, "ошибка")
				return
			}
		}
	}
	//получаем все стороние доли, к которым есть доступ на чтение у данного пользователя
	rows3, err := db.Query(`SELECT name_percentage, id_wallet FROM rights WHERE id_user = $1`, userId)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 0, http.StatusInternalServerError, "ошибка")
		return
	}
	defer rows3.Close()
	for rows3.Next() {
		var namePercentage string
		var idWallet int
		err = rows3.Scan(&namePercentage, &idWallet)
		if err != nil {
			fmt.Println(err)
			CustomError(w, 0, http.StatusInternalServerError, "ошибка")
			return
		}
		dataWallets.OutsidePercentage = append(dataWallets.OutsidePercentage, OutsidePercentage{IDWallet: idWallet, PercentageName: namePercentage})
	}
	//получаем данные каждой сторонней доли
	for ind, zn := range dataWallets.OutsidePercentage {
		rows2, err := db.Query(`SELECT percentage_rub, profit_month_rub, profit_month_perc, profit_year_rub, profit_year_perc, profit_all_time_rub, profit_all_time_perc 
		FROM wallet_percentage WHERE id_wallet = $1 AND name_percentage = $2`, zn.IDWallet, zn.PercentageName)
		if err != nil {
			fmt.Println(err)
			CustomError(w, 0, http.StatusInternalServerError, "ошибка")
			return
		}
		defer rows2.Close()
		if rows2.Next() {
			err = rows2.Scan(&dataWallets.OutsidePercentage[ind].SizePercentage, &dataWallets.OutsidePercentage[ind].ProfitMonthRub, &dataWallets.OutsidePercentage[ind].ProfitMonthPerc, &dataWallets.OutsidePercentage[ind].ProfitYearRub, &dataWallets.OutsidePercentage[ind].ProfitYearPerc, &dataWallets.OutsidePercentage[ind].ProfitAllTimeRub, &dataWallets.OutsidePercentage[ind].ProfitAllTimePerc)
			if err != nil {
				fmt.Println(err)
				CustomError(w, 0, http.StatusInternalServerError, "ошибка")
				return
			}
		}
	}
	//кодируем в json и отправляем клиенту
	jsonBytes, err := json.Marshal(dataWallets)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 0, http.StatusInternalServerError, "ошибка")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(jsonBytes)
}

func walletDelete(w http.ResponseWriter, r *http.Request, userId int) {
	var importData struct {
		Idwallet int `json:"idwallet"`
	}
	//декодируем json
	err := json.NewDecoder(r.Body).Decode(&importData)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 3, http.StatusBadRequest, "невозможно прочитать JSON")
		return
	}
	//проверяем наличие прав
	var existsWallet bool
	err = db.QueryRow(`SELECT EXISTS (SELECT 1 FROM wallet_owners WHERE id_user = $1 AND id_wallet = $2)`, userId, importData.Idwallet).Scan(&existsWallet)
	if err != nil || !existsWallet { //если нет прав или проверка не пройдена
		fmt.Println(err)
		CustomError(w, 8, http.StatusConflict, "не удалось получить доступ")
		return
	}
	//удаляем таблицу с зависимостями
	_, err = db.Exec("DELETE FROM wallet WHERE id = $1", importData.Idwallet)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 0, http.StatusInternalServerError, "ошибка")
		return
	}
	fmt.Println("таблица удалена с зависимостями")
}

func percentageDelete(w http.ResponseWriter, r *http.Request, userId int) {
	var importData struct {
		Idwallet         int     `json:"idwallet"`
		Namepercentage   string  `json:"namepercentage"`
		Newsizewalletrub float64 `json:"newsizewalletrub"`
	}
	//декодируем json
	err := json.NewDecoder(r.Body).Decode(&importData)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 3, http.StatusBadRequest, "невозможно прочитать JSON")
		return
	}
	//вызываем функцию пересчета
	var dataRecalculation1 dataRecalculation
	dataRecalculation1.Idwallet = importData.Idwallet
	dataRecalculation1.NewSizerub = importData.Newsizewalletrub
	walletRecalculation(w, userId, dataRecalculation1)
	//проверяем наличие прав
	var existsWallet bool
	err = db.QueryRow(`SELECT EXISTS (SELECT 1 FROM wallet_owners WHERE id_user = $1 AND id_wallet = $2)`, userId, importData.Idwallet).Scan(&existsWallet)
	if err != nil || !existsWallet { //если нет прав или проверка не пройдена
		fmt.Println(err)
		CustomError(w, 8, http.StatusConflict, "не удалось получить доступ")
		return
	}
	//проверка на существование доли в заданном кошельке
	var existsPercentage bool
	err = db.QueryRow(`SELECT EXISTS (SELECT 1 FROM wallet_percentage WHERE name_percentage = $1 AND id_wallet = $2)`, importData.Namepercentage, importData.Idwallet).Scan(&existsPercentage)
	if err != nil || !existsPercentage { //если не уникальный или ошибка проверки уникальности
		fmt.Println(err)
		CustomError(w, 4, http.StatusConflict, "не удалось проверить уникальность")
		return
	}
	//получаем остаток
	rows, err := db.Query(`SELECT percentage_rub FROM wallet_percentage
	WHERE id_wallet = $1 AND name_percentage = $2`, importData.Idwallet, importData.Namepercentage)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 0, http.StatusInternalServerError, "ошибка 1")
		return
	}
	defer rows.Close()
	var percentageSize float64
	rows.Next()
	err = rows.Scan(&percentageSize)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 0, http.StatusInternalServerError, "ошибка 2")
		return
	}
	//удаляем
	_, err = db.Exec("DELETE FROM wallet_percentage WHERE name_percentage = $1", importData.Namepercentage)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 0, http.StatusInternalServerError, "ошибка")
		return
	}
	//получаем текущее значение кошелька
	rows2, err := db.Query(`SELECT new_size_wallet_rub FROM change_recalculation_log
	WHERE id_wallet = $1 ORDER BY date_operation DESC 
	LIMIT 1;`, importData.Idwallet)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 0, http.StatusInternalServerError, "ошибка")
		return
	}
	defer rows2.Close()
	rows2.Next()
	err = rows2.Scan(&dataRecalculation1.NewSizerub)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 0, http.StatusInternalServerError, "ошибка")
		return
	}
	//вычитаем остаток
	dataRecalculation1.NewSizerub -= percentageSize
	//обновляем процент доли
	_, err = db.Exec(`UPDATE wallet_percentage SET percentage_perc = percentage_rub / $1
	WHERE id_wallet = $2`, dataRecalculation1.NewSizerub, importData.Idwallet)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 0, http.StatusInternalServerError, "не удалось изменить данные")
		return
	}
	//создаем запись в журнале об обнулении доли
	_, err = db.Exec(`INSERT INTO change_recalculation_log 
	(id_user, id_wallet, name_percentage, new_size_wallet_rub, new_size_percentage_rub, change_percentage_rub, date_operation) 
	VALUES ($1, $2, $3, $4, $5, $6, NOW())`, userId, importData.Idwallet, importData.Namepercentage, dataRecalculation1.NewSizerub, 0, -percentageSize)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 10, http.StatusInternalServerError, "не удалось создать запись в журнале")
		return
	}
	//пересчитуем с новым значением кошелька
	walletRecalculation(w, userId, dataRecalculation1)
}

func percentageChange(w http.ResponseWriter, r *http.Request, userId int) {
	var importData struct {
		Idwallet            int     `json:"idwallet"`
		Namepercentage      string  `json:"namepercentage"`
		Changepercentagerub float64 `json:"changepercentagerub"`
		Newsizewalletrub    float64 `json:"newsizewalletrub"`
	}
	//декодируем json
	err := json.NewDecoder(r.Body).Decode(&importData)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 3, http.StatusBadRequest, "невозможно прочитать JSON")
		return
	}
	//вызываем функцию пересчета
	var dataRecalculation1 dataRecalculation
	dataRecalculation1.Idwallet = importData.Idwallet
	dataRecalculation1.NewSizerub = importData.Newsizewalletrub
	walletRecalculation(w, userId, dataRecalculation1)
	//проверяем наличие прав
	var existsWallet bool
	err = db.QueryRow(`SELECT EXISTS (SELECT 1 FROM wallet_owners WHERE id_user = $1 AND id_wallet = $2)`, userId, importData.Idwallet).Scan(&existsWallet)
	if err != nil || !existsWallet { //если нет прав или проверка не пройдена
		fmt.Println(err)
		CustomError(w, 8, http.StatusConflict, "не удалось получить доступ")
		return
	}
	//проверка на существование доли в заданном кошельке
	var existsPercentage bool
	err = db.QueryRow(`SELECT EXISTS (SELECT 1 FROM wallet_percentage WHERE name_percentage = $1 AND id_wallet = $2)`, importData.Namepercentage, importData.Idwallet).Scan(&existsPercentage)
	if err != nil || !existsPercentage { //если не уникальный или ошибка проверки уникальности
		fmt.Println(err)
		CustomError(w, 4, http.StatusConflict, "не удалось проверить уникальность")
		return
	}
	//изменяем долю в таблице долей и получаем новое значение
	var newPercentageSize float64
	err = db.QueryRow(`UPDATE wallet_percentage SET percentage_rub = percentage_rub + $1 
	WHERE id_wallet = $2 AND name_percentage = $3 RETURNING percentage_rub`, importData.Changepercentagerub, importData.Idwallet, importData.Namepercentage).Scan(&newPercentageSize)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 0, http.StatusInternalServerError, "не удалось изменить данные")
		return
	}
	//новое значение размера кошелька
	dataRecalculation1.NewSizerub += importData.Changepercentagerub
	//обновляем процент доли
	_, err = db.Exec(`UPDATE wallet_percentage SET percentage_perc = percentage_rub / $1
	WHERE id_wallet = $2`, dataRecalculation1.NewSizerub, importData.Idwallet)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 0, http.StatusInternalServerError, "не удалось изменить данные")
		return
	}
	//записываем в журнал изменение доли
	_, err = db.Exec(`INSERT INTO change_recalculation_log 
	(id_user, id_wallet, name_percentage, new_size_wallet_rub, new_size_percentage_rub, change_percentage_rub, date_operation) 
	VALUES ($1, $2, $3, $4, $5, $6, NOW())`, userId, importData.Idwallet, importData.Namepercentage, dataRecalculation1.NewSizerub, newPercentageSize, importData.Changepercentagerub)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 10, http.StatusInternalServerError, "не удалось создать запись в журнале")
		return
	}
	//перезаписываем размер кошелька на новый в таблице кошелька
	_, err = db.Exec(`UPDATE wallet SET size = $1
	WHERE id = $2`, dataRecalculation1.NewSizerub, importData.Idwallet)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 0, http.StatusInternalServerError, "не удалось изменить данные")
		return
	}
	//пересчитуем доли с новым значением кошелька
	walletRecalculation(w, userId, dataRecalculation1)
}

// готово
func walletRecalculationHandler(w http.ResponseWriter, r *http.Request, userId int) {
	var importData dataRecalculation
	//декодируем json
	err := json.NewDecoder(r.Body).Decode(&importData)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 3, http.StatusBadRequest, "невозможно прочитать JSON 2")
		return
	}
	//вызываем функцию пересчета
	walletRecalculation(w, userId, importData)
}

// потоко обезопасить, так как может вызываться одновременно с нескольких функций, несколькими пользователями-----------------------------------------------------------------------------------------------------------
func walletRecalculation(w http.ResponseWriter, userId int, importData dataRecalculation) {
	//проверяем наличие прав
	var existsWallet bool
	err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM wallet_owners WHERE id_user = $1 AND id_wallet = $2)`, userId, importData.Idwallet).Scan(&existsWallet)
	if err != nil || !existsWallet { //если нет прав или проверка не пройдена
		fmt.Println(err)
		CustomError(w, 8, http.StatusConflict, "не удалось получить доступ")
		return
	}
	//получаем значения всех долей в указанном кошельке
	rows1, err := db.Query(`SELECT name_percentage, percentage_rub, percentage_perc FROM wallet_percentage WHERE id_wallet = $1`, importData.Idwallet)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 0, http.StatusInternalServerError, "ошибка 1")
		return
	}
	defer rows1.Close()
	//сохраняем данные в слайс структур
	type percentageData struct {
		NamePercentage string  `json:"namepercentage"`
		PercentageRub  float64 `json:"percentagerub"`
		PercentagePerc float64 `json:"percentageperc"`
	}
	type statisticsData struct {
		ProfitMonthRub    float64 `json:"profitmonthrub"`
		ProfitMonthPerc   float64 `json:"profitmonthperc"`
		ProfitYearRub     float64 `json:"profityearrub"`
		ProfitYearPerc    float64 `json:"profityearperc"`
		ProfitAllTimeRub  float64 `json:"profitalltimerub"`
		ProfitAllTimePerc float64 `json:"profitalltimeperc"`
	}
	var percentageData1 []percentageData
	var statisticsData1 []statisticsData
	for rows1.Next() {
		var namePercentage string
		var percentageRub float64
		var percentagePerc float64
		err = rows1.Scan(&namePercentage, &percentageRub, &percentagePerc)
		if err != nil {
			fmt.Println(err)
			CustomError(w, 0, http.StatusInternalServerError, "ошибка 2")
			return
		}
		percentageData1 = append(percentageData1, percentageData{NamePercentage: namePercentage, PercentageRub: percentageRub, PercentagePerc: percentagePerc})
	}
	if err := rows1.Err(); err != nil {
		fmt.Println(err)
		CustomError(w, 0, http.StatusInternalServerError, "ошибка чтения")
		return
	}
	//пересчитуем доли (находим новые значнеия)
	for ind, _ := range percentageData1 {
		percentageData1[ind].PercentageRub = percentageData1[ind].PercentagePerc * importData.NewSizerub
	}
	//находим прибль за все время для каждой доли
	for ind, zn := range percentageData1 {
		//получаем все вносы/выносы
		rows6, err := db.Query(`SELECT change_percentage_rub
		FROM change_recalculation_log
		WHERE id_wallet = $1 AND name_percentage = $2`, importData.Idwallet, zn.NamePercentage)
		if err != nil {
			fmt.Println(err)
			CustomError(w, 0, http.StatusInternalServerError, "ошибка 3")
			return
		}
		defer rows6.Close()
		var allChange float64 = 0
		for rows6.Next() {
			var change float64
			err = rows6.Scan(&change)
			if err != nil {
				fmt.Println(err)
				CustomError(w, 0, http.StatusInternalServerError, "ошибка 4")
				return
			}
			allChange += change
		}
		//расчитываем результат и сохраняем в структуру
		statisticsData1 = append(statisticsData1, statisticsData{ProfitAllTimeRub: zn.PercentageRub - allChange})
		statisticsData1[ind].ProfitAllTimePerc = statisticsData1[ind].ProfitAllTimeRub / allChange
	}
	//находим прибль за год для каждой доли
	for ind, zn := range percentageData1 {
		//получаем последнюю запись не этого года
		rows2, err := db.Query(`SELECT new_size_percentage_rub, date_operation
		FROM change_recalculation_log
		WHERE EXTRACT(YEAR FROM date_operation) < EXTRACT(YEAR FROM CURRENT_DATE)
		AND id_wallet = $1 AND name_percentage = $2
		ORDER BY date_operation DESC LIMIT 1`, importData.Idwallet, zn.NamePercentage)
		if err != nil {
			fmt.Println(err)
			CustomError(w, 0, http.StatusInternalServerError, "ошибка 5")
			return
		}
		defer rows2.Close()
		var oldPercentageSize float64
		var oldDateOperation time.Time
		if rows2.Next() {
			err = rows2.Scan(&oldPercentageSize, &oldDateOperation)
			if err != nil {
				fmt.Println(err)
				CustomError(w, 0, http.StatusInternalServerError, "ошибка 6")
				return
			}
		} else {
			fmt.Println("Нет строк для чтения")
			statisticsData1[ind].ProfitYearPerc = statisticsData1[ind].ProfitAllTimePerc
			statisticsData1[ind].ProfitYearRub = statisticsData1[ind].ProfitAllTimeRub
			continue
		}
		//получаем все изменения c последней записи прошлого года до сейчас
		rows3, err := db.Query(`SELECT change_percentage_rub FROM change_recalculation_log 
		WHERE date_operation >= $1 AND date_operation <= now() AND id_wallet = $2 AND name_percentage = $3`, oldDateOperation.Add(time.Minute), importData.Idwallet, zn.NamePercentage)
		if err != nil {
			fmt.Println(err)
			CustomError(w, 0, http.StatusInternalServerError, "ошибка 7")
			return
		}
		defer rows3.Close()
		var allChangeYear float64 = 0
		for rows3.Next() {
			var changeYear float64
			err = rows3.Scan(&changeYear)
			if err != nil {
				fmt.Println(err)
				CustomError(w, 0, http.StatusInternalServerError, "ошибка 8")
				return
			}
			allChangeYear += changeYear
		}
		//получаем прибль за данный период
		profitRub := zn.PercentageRub - oldPercentageSize - allChangeYear
		//вычисляем прибыль за год
		nowDate := time.Now().UTC()
		deltaOldToNow := nowDate.Sub(oldDateOperation)
		startOfYear := time.Date(nowDate.Year(), 1, 1, 0, 0, 0, 0, nowDate.Location())
		deltaStartToNow := nowDate.Sub(startOfYear)
		lastYear := (float64(deltaStartToNow.Hours()) / float64(deltaOldToNow.Hours()))
		profitYearRub := lastYear * profitRub
		profitYearPerc := profitYearRub / oldPercentageSize
		statisticsData1[ind].ProfitYearRub = profitYearRub
		statisticsData1[ind].ProfitYearPerc = profitYearPerc
	}
	//находим прибль за месяц //без теста
	for ind, zn := range percentageData1 {
		//получаем последнюю запись не в этом месяце
		rows4, err := db.Query(`SELECT new_size_percentage_rub, date_operation
		FROM change_recalculation_log
		WHERE (EXTRACT(MONTH FROM date_operation) != EXTRACT(MONTH FROM CURRENT_DATE)
  		OR EXTRACT(YEAR FROM date_operation) != EXTRACT(YEAR FROM CURRENT_DATE))
		AND id_wallet = $1 AND name_percentage = $2
		ORDER BY date_operation DESC LIMIT 1`, importData.Idwallet, zn.NamePercentage)
		if err != nil {
			fmt.Println(err)
			CustomError(w, 0, http.StatusInternalServerError, "ошибка 9")
			return
		}
		defer rows4.Close()
		var oldPercentageSize float64
		var oldDateOperation time.Time
		if rows4.Next() {
			err = rows4.Scan(&oldPercentageSize, &oldDateOperation)
			if err != nil {
				fmt.Println(err)
				CustomError(w, 0, http.StatusInternalServerError, "ошибка 10")
				return
			}
		} else {
			fmt.Println("Нет строк для чтения")
			statisticsData1[ind].ProfitMonthPerc = statisticsData1[ind].ProfitAllTimePerc
			statisticsData1[ind].ProfitMonthRub = statisticsData1[ind].ProfitAllTimeRub
			continue
		}
		//получаем все изменения в этом месяце
		rows5, err := db.Query(`SELECT change_percentage_rub FROM change_recalculation_log 
		WHERE date_operation >= $1 AND date_operation <= now() AND id_wallet = $2 AND name_percentage = $3`, oldDateOperation.Add(time.Minute), importData.Idwallet, zn.NamePercentage)
		if err != nil {
			fmt.Println(err)
			CustomError(w, 0, http.StatusInternalServerError, "ошибка 11")
			return
		}
		defer rows5.Close()
		var allChangeMonth float64 = 0
		for rows5.Next() {
			var changeMonth float64
			err = rows5.Scan(&changeMonth)
			if err != nil {
				fmt.Println(err)
				CustomError(w, 0, http.StatusInternalServerError, "ошибка 12")
				return
			}
			allChangeMonth += changeMonth
		}
		//вычисляем прибль за данный период
		profitRub := zn.PercentageRub - oldPercentageSize - allChangeMonth
		//вычисляем прибль за текущий месяц
		nowDate := time.Now().UTC()
		deltaOldToNow := nowDate.Sub(oldDateOperation)
		startOfMonth := time.Date(nowDate.Year(), nowDate.Month(), 1, 0, 0, 0, 0, nowDate.Location())
		deltaStartToNow := nowDate.Sub(startOfMonth)
		lastMonth := (float64(deltaStartToNow.Hours()) / float64(deltaOldToNow.Hours()))
		profitMonthRub := lastMonth * profitRub
		profitMonthPerc := profitMonthRub / oldPercentageSize
		statisticsData1[ind].ProfitMonthRub = profitMonthRub
		statisticsData1[ind].ProfitMonthPerc = profitMonthPerc
	}
	//сохраняем полученные результаты в wallet_percentage, переводя из дроби в процент
	for ind, zn := range statisticsData1 {
		_, err = db.Exec(`UPDATE wallet_percentage
		SET percentage_rub = $3, profit_month_rub = $4, profit_month_perc = $5, profit_year_rub = $6, profit_year_perc = $7, profit_all_time_rub = $8, profit_all_time_perc = $9, percentage_perc = $10
		WHERE name_percentage = $1 AND id_wallet = $2`, percentageData1[ind].NamePercentage, importData.Idwallet, percentageData1[ind].PercentageRub, zn.ProfitMonthRub, zn.ProfitMonthPerc*100, zn.ProfitYearRub, zn.ProfitYearPerc*100, zn.ProfitAllTimeRub, zn.ProfitAllTimePerc*100, percentageData1[ind].PercentagePerc)
		if err != nil {
			fmt.Println(err)
			CustomError(w, 0, http.StatusInternalServerError, "ошибка 13")
			return
		}
	}
	//сохраняем полученные результаты в журнале
	for _, zn := range percentageData1 {
		_, err = db.Exec(`INSERT INTO change_recalculation_log 
		(id_user, id_wallet, name_percentage, new_size_wallet_rub, new_size_percentage_rub, change_percentage_rub, date_operation) 
		VALUES ($1, $2, $3, $4, $5, $6, NOW())`, userId, importData.Idwallet, zn.NamePercentage, importData.NewSizerub, zn.PercentageRub, 0)
		if err != nil {
			fmt.Println(err)
			CustomError(w, 0, http.StatusInternalServerError, "ошибка 14")
			return
		}
	}
	//получаем статистические значения кошелька
	var walletStatistics statisticsData
	var sumProfitAllTime float64
	var sumProfitMonth float64
	var sumProfitYear float64
	for _, zn := range statisticsData1 {
		walletStatistics.ProfitAllTimeRub += zn.ProfitAllTimeRub
		walletStatistics.ProfitMonthRub += zn.ProfitMonthRub
		walletStatistics.ProfitYearRub += zn.ProfitYearRub
		sumProfitAllTime += zn.ProfitAllTimePerc
		sumProfitMonth += zn.ProfitMonthPerc
		sumProfitYear += zn.ProfitYearPerc
	}
	var len1 float64 = float64(len(statisticsData1))
	walletStatistics.ProfitAllTimePerc = sumProfitAllTime / len1
	walletStatistics.ProfitMonthPerc = sumProfitMonth / len1
	walletStatistics.ProfitYearPerc = sumProfitYear / len1
	//перезаписываем статистические значения кошелька, переводя из дроби в процент
	_, err = db.Exec(`UPDATE wallet
	SET size = $1, profit_month_rub = $2, profit_month_perc = $3, profit_year_rub = $4, profit_year_perc= $5, profit_all_time_rub = $6, profit_all_time_perc = $7
	WHERE id = $8`, importData.NewSizerub, walletStatistics.ProfitMonthRub, walletStatistics.ProfitMonthPerc*100, walletStatistics.ProfitYearRub, walletStatistics.ProfitYearPerc*100, walletStatistics.ProfitAllTimeRub, walletStatistics.ProfitAllTimePerc*100, importData.Idwallet)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 0, http.StatusInternalServerError, "ошибка 15")
		return
	}
}

// готово
func walletCreate(w http.ResponseWriter, r *http.Request, userId int) {
	var data struct {
		Namepercentage string  `json:"namepercentage"`
		Sizerub        float64 `json:"sizerub"`
	}
	type exportIdWallet struct {
		IdWallet int `json:"idwallet"`
	}

	//декодируем json
	err := json.NewDecoder(r.Body).Decode(&data)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 3, http.StatusBadRequest, "невозможно прочитать JSON")
		return
	}
	//создаем кошелек и получаем его id
	var exportIdWallet1 exportIdWallet
	err = db.QueryRow(`INSERT INTO wallet 
	(size, profit_month_rub, profit_month_perc, profit_year_rub, profit_year_perc, profit_all_time_rub, profit_all_time_perc) 
	VALUES ($1, $2, $2, $2, $2, $2, $2) RETURNING id`, data.Sizerub, 0).Scan(&exportIdWallet1.IdWallet)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 16, http.StatusInternalServerError, "не удалось создать кошелек")
		return
	}
	//создаем долю в таблице долей
	_, err = db.Exec(`INSERT INTO wallet_percentage 
	(name_percentage, percentage_rub, id_wallet, profit_month_rub, profit_month_perc, profit_year_rub, profit_year_perc, profit_all_time_rub, profit_all_time_perc, percentage_perc) 
	VALUES ($1,$2,$3,$4,$4,$4,$4,$4,$4,$5)`, data.Namepercentage, data.Sizerub, exportIdWallet1.IdWallet, 0, 1)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 16, http.StatusInternalServerError, "не удалось создать запись в таблице долей")
		return
	}
	//создаем запись в журнале о появлении кошелька
	_, err = db.Exec(`INSERT INTO change_recalculation_log 
	(id_user, id_wallet, name_percentage, new_size_wallet_rub, new_size_percentage_rub, change_percentage_rub, date_operation) 
	VALUES ($1, $2, $3, $4, $4, $4, NOW())`, userId, exportIdWallet1.IdWallet, data.Namepercentage, data.Sizerub)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 10, http.StatusInternalServerError, "не удалось создать запись в журнале")
		return
	}
	//выдаем права на редактирование долей внутри кошелька и самого кошелека
	_, err = db.Exec(`INSERT INTO wallet_owners (id_user, id_wallet) VALUES ($1, $2)`, userId, exportIdWallet1.IdWallet)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 15, http.StatusInternalServerError, "не удалось выдать права")
		return
	}

	jsonBytes, err := json.Marshal(exportIdWallet1)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 0, http.StatusInternalServerError, "ошибка")
		return
	}
	//возвращаем токен в ответе
	w.Header().Set("Content-Type", "application/json")
	w.Write(jsonBytes)
}

// готово
func percentageCreate(w http.ResponseWriter, r *http.Request, userId int) {
	var importData struct {
		Idwallet         int     `json:"idwallet"`
		Namepercentage   string  `json:"namepercentage"`
		Sizerub          float64 `json:"sizerub"`
		Newsizewalletrub float64 `json:"newsizewalletrub"`
	}
	//декодируем json
	err := json.NewDecoder(r.Body).Decode(&importData)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 3, http.StatusBadRequest, "невозможно прочитать JSON 1")
		return
	}
	//вызываем функцию пересчета
	fmt.Println("начало пересчета")
	var dataRecalculation1 dataRecalculation
	dataRecalculation1.Idwallet = importData.Idwallet
	dataRecalculation1.NewSizerub = importData.Newsizewalletrub
	walletRecalculation(w, userId, dataRecalculation1)
	fmt.Println("конец пересчета")
	//проверяем наличие прав
	var existsWallet bool
	err = db.QueryRow(`SELECT EXISTS (SELECT 1 FROM wallet_owners WHERE id_user = $1 AND id_wallet = $2)`, userId, importData.Idwallet).Scan(&existsWallet)
	if err != nil || !existsWallet { //если нет прав или проверка не пройдена
		fmt.Println(err)
		CustomError(w, 8, http.StatusConflict, "не удалось получить доступ")
		return
	}
	//проверка на существование доли в заданном кошельке
	var existsPercentage bool
	err = db.QueryRow(`SELECT EXISTS (SELECT 1 FROM wallet_percentage WHERE name_percentage = $1 AND id_wallet = $2)`, importData.Namepercentage, importData.Idwallet).Scan(&existsPercentage)
	if err != nil || existsPercentage { //если не уникальный или ошибка проверки уникальности
		fmt.Println(err)
		CustomError(w, 4, http.StatusConflict, "не удалось проверить уникальность")
		return
	}
	//новое значение размера кошелька
	dataRecalculation1.NewSizerub += importData.Sizerub
	//изменяем размер кошелька на новый
	_, err = db.Exec(`UPDATE wallet SET size = $2 WHERE id = $1`, importData.Idwallet, dataRecalculation1.NewSizerub)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 0, http.StatusInternalServerError, "ошибка")
		return
	}
	//создаем долю в кошельке
	_, err = db.Exec(`INSERT INTO wallet_percentage 
	(name_percentage, percentage_rub, id_wallet, profit_month_rub, profit_month_perc, profit_year_rub, profit_year_perc, profit_all_time_rub, profit_all_time_perc, percentage_perc) 
	VALUES ($1, $2, $3, $4, $4, $4, $4, $4, $4, $5)`, importData.Namepercentage, importData.Sizerub, importData.Idwallet, 0, 0)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 11, http.StatusInternalServerError, "не удалось создать кошелек")
		return
	}
	//обнавляем проценты кошелька для всех долей
	_, err = db.Exec(`UPDATE wallet_percentage SET percentage_perc = percentage_rub / $2 WHERE id_wallet = $1`, importData.Idwallet, dataRecalculation1.NewSizerub)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 0, http.StatusInternalServerError, "ошибка")
		return
	}
	//создаем запись в журнале о появлении доли (первая ее запись)
	_, err = db.Exec(`INSERT INTO change_recalculation_log 
	(id_user, id_wallet, name_percentage, new_size_wallet_rub, new_size_percentage_rub, change_percentage_rub, date_operation) 
	VALUES ($1, $2, $3, $4, $5, $5, NOW())`, userId, importData.Idwallet, importData.Namepercentage, dataRecalculation1.NewSizerub, importData.Sizerub)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 10, http.StatusInternalServerError, "не удалось создать запись в журнале")
		return
	}
	//выполняем пересчет для получения новой ститистики с учетом новых значений
	walletRecalculation(w, userId, dataRecalculation1)
}

// готово
func userAuthorization(w http.ResponseWriter, r *http.Request) {
	type tokenst struct {
		Token string `json:"token"`
	}
	//декодируем json
	var user User
	err := json.NewDecoder(r.Body).Decode(&user)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 3, http.StatusBadRequest, "невозможно прочитать JSON")
		return
	}
	//ищем строки с подходящим логиным и паролем
	rows, err := db.Query(`SELECT id FROM users WHERE
	name = $1 AND crypt($2, password) = password`, user.Username, user.Password)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 7, http.StatusInternalServerError, "ошибка авторизации")
		return
	}
	defer rows.Close()
	//если такие есть, то мы записываем id этого пользователя
	if rows.Next() {
		fmt.Println("авторизация успешна")
		var id int
		err = rows.Scan(&id)
		if err != nil {
			fmt.Println(err)
			CustomError(w, 0, http.StatusInternalServerError, "ошибка")
			return
		}
		//генерируем токен
		token, err := GenerateToken(id)
		if err != nil {
			fmt.Println(err)
			CustomError(w, 0, http.StatusInternalServerError, "ошибка")
			return
		}
		//размещаем в структуре под ключ и кодируем в json
		response := tokenst{Token: token}
		jsonBytes, err := json.Marshal(response)
		if err != nil {
			fmt.Println(err)
			CustomError(w, 0, http.StatusInternalServerError, "ошибка")
			return
		}
		//возвращаем токен в ответе
		w.Header().Set("Content-Type", "application/json")
		w.Write(jsonBytes)
		fmt.Println("токен выдан")
	} else {
		CustomError(w, 7, http.StatusConflict, "ошибка авторизации")
		return
	}
}

// готово
func userCreate(w http.ResponseWriter, r *http.Request) {
	//декодируем json
	var user User
	err := json.NewDecoder(r.Body).Decode(&user)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 3, http.StatusBadRequest, "невозможно прочитать JSON")
		return
	}
	//проверяю, существует ли пользователь с таким именем
	var exists bool
	err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM users WHERE name = $1)", user.Username).Scan(&exists)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 4, http.StatusConflict, "не удалось проверить уникальность пользователя")
		return
	}
	//если существует
	if exists {
		CustomError(w, 1, http.StatusConflict, "пользователь с данным именем уже существует")
		return
	}
	//создание пользователя
	_, err = db.Exec(`INSERT INTO users (name, password) VALUES
	($1, crypt($2, gen_salt('md5')))`, user.Username, user.Password)
	if err != nil {
		fmt.Println(err)
		CustomError(w, 2, http.StatusInternalServerError, "не удалось создать пользователя")
		return
	}
	//сообщаем об успешном создании
	w.WriteHeader(http.StatusCreated)
}
