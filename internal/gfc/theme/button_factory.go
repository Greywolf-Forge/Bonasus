package theme

func ButtonFactoryStyle(id int32) string {
	names := [...]string{
		"GFC_Control_StandardButton_Style",
		"GFC_Control_EtchedButton_Style",
		"GFC_Control_FlatButton_Style",
		"GFC_Control_ImageButton_Style",
		"GFC_Control_LabelButton_Style",
		"GFC_Control_LinkButton_Style",
		"GFC_Control_SquareButton_Style",
		"GFC_Control_ToolButton_Style",
		"GFC_Control_DefaultButton_Style",
		"SF_CtrlTheme_Civ4_Control_Button_Circle_Style",
		"SF_CtrlTheme_Civ4_Control_Button_City_B01_Style",
		"SF_CtrlTheme_Civ4_Control_Button_City_B02TL_Style",
		"SF_CtrlTheme_Civ4_Control_Button_City_B02TR_Style",
		"SF_CtrlTheme_Civ4_Control_Button_City_B02BL_Style",
		"SF_CtrlTheme_Civ4_Control_Button_City_B02BR_Style",
		"SF_CtrlTheme_Civ4_Control_Button_City_B03TL_Style",
		"SF_CtrlTheme_Civ4_Control_Button_City_B03TC_Style",
		"SF_CtrlTheme_Civ4_Control_Button_City_B03TR_Style",
		"SF_CtrlTheme_Civ4_Control_Button_City_B03BL_Style",
		"SF_CtrlTheme_Civ4_Control_Button_City_B03BC_Style",
		"SF_CtrlTheme_Civ4_Control_Button_City_B03BR_Style",
		"SF_CtrlTheme_Civ4_Control_Button_Flat_Style",
		"SF_CtrlTheme_Civ4_Control_Button_Plus_Style",
		"SF_CtrlTheme_Civ4_Control_Button_Minus_Style",
		"SF_CtrlTheme_Civ4_Control_Button_Main_ArrowL_Style",
		"SF_CtrlTheme_Civ4_Control_Button_Main_ArrowR_Style",
	}
	if id < 0 || int64(id) >= int64(len(names)) {
		return ""
	}
	return names[id]
}
